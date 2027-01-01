package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"proxy_dispatcher/internal/mihomo"
	"proxy_dispatcher/internal/routing"
	"proxy_dispatcher/internal/settings"
	"proxy_dispatcher/internal/status"
	"proxy_dispatcher/internal/transfer"
)

// ImportConfiguration 用其他电脑导出的设置取代这台电脑的，然后重新开始，现有的连接会断开。
// 先在另一个文件夹里试一遍，不能使用时什么都不改。启动完成之前也能使用。
func (dispatcher *Dispatcher) ImportConfiguration(ctx context.Context, file transfer.File) (status.ImportReport, error) {
	var report status.ImportReport
	if err := file.Check(time.Now()); err != nil {
		return report, err
	}
	if !dispatcher.coreChange.TryLock() {
		return report, status.ErrNotReady
	}
	isRestarting := false
	defer func() {
		if !isRestarting {
			dispatcher.coreChange.Unlock()
		}
	}()
	// 用户可能已经关掉页面，仍然要完成
	ctx = context.WithoutCancel(ctx)
	if err := dispatcher.rehearseImport(ctx, file); err != nil {
		return report, err
	}
	plan, err := dispatcher.planImport(file, dispatcher.settings.DataDir)
	if err != nil {
		return report, err
	}
	install := func(context.Context) error {
		former, err := plan.files.present()
		if err != nil {
			return err
		}
		backup := filepath.Join(dispatcher.settings.DataDir, "before_import", time.Now().Format("20060102_150405"))
		hasBackup, err := former.copyTo(backup)
		if err != nil {
			return err
		}
		if hasBackup {
			report.BackupDirectory = backup
		}
		if err := plan.files.write(); err != nil {
			return errors.Join(err, former.write())
		}
		isRestarting = true
		dispatcher.restart = restartPlan{configured: plan.configured, undo: former.write}
		dispatcher.logger.Info("restarting to use the imported configuration", "former", report.BackupDirectory)
		dispatcher.stop(errRestartRequested)
		return nil
	}
	// 在主循环里写入，否则同时进行的其他操作可能又把原来的内容存回去。还没有启动完成时不会有这样的操作
	if dispatcher.isReady() {
		err = dispatcher.execute(ctx, install)
	} else {
		err = install(ctx)
	}
	if err != nil {
		return report, err
	}
	report.StaticSources, report.ProgramSources = []string{}, []string{}
	for _, source := range plan.sources {
		switch source.Kind() {
		case settings.SourceKindFile:
			report.StaticSources = append(report.StaticSources, source.Name)
		case settings.SourceKindClient, settings.SourceKindLocalProxy:
			report.ProgramSources = append(report.ProgramSources, source.Name)
		}
	}
	return report, nil
}

func (dispatcher *Dispatcher) planImport(file transfer.File, dataDir string) (*importPlan, error) {
	configPath := dispatcher.preferences.configured.ConfigPath
	if configPath == "" {
		configPath = dispatcher.newConfigPath
	}
	return planImport(file, dispatcher.preferences.configured, dispatcher.settings.Preferences(), configPath, dataDir)
}

// rehearseImport 在临时的文件夹里放好全部内容，让 mihomo 校验，正在使用的文件不受影响。
func (dispatcher *Dispatcher) rehearseImport(ctx context.Context, file transfer.File) error {
	directory, err := os.MkdirTemp(dispatcher.settings.DataDir, "import_check_")
	if err != nil {
		return err
	}
	defer os.RemoveAll(directory)
	plan, err := dispatcher.planImport(file, directory)
	if err != nil {
		return err
	}
	delete(plan.files, plan.configPath)
	if err := plan.files.write(); err != nil {
		return err
	}
	if err := checkChoices(directory, plan); err != nil {
		return err
	}
	for _, database := range []mihomo.Database{dispatcher.ipDatabase, dispatcher.domainDatabase} {
		// 缺少时不在这里下载，重新启动之后会处理
		_ = os.Link(filepath.Join(dispatcher.settings.DataDir, database.Name), filepath.Join(directory, database.Name))
	}
	plan.effective.ChinaDirect = plan.effective.ChinaDirect && dispatcher.ipDatabase.Exists(directory)
	return dispatcher.rehearse(ctx, plan.effective)
}

// checkChoices 确认每一项改动都能读出来。平时读不出来的会被忽略，导入时应该告诉用户文件有问题。
func checkChoices(directory string, plan *importPlan) error {
	sources, err := loadSources(filepath.Join(directory, addedSourcesFile), plan.effective.Sources)
	if err != nil {
		return err
	}
	services, err := loadServices(filepath.Join(directory, "services.json"), plan.effective)
	if err != nil {
		return err
	}
	routed, err := services.routingServices()
	if err != nil {
		return err
	}
	rules, err := loadPageRules(directory, routing.Checker{Services: routed})
	if err != nil {
		return err
	}
	if sources.damagedCopy != "" || services.damagedCopy != "" || rules.damagedCopy != "" {
		return settings.ProblemTransferInvalid
	}
	return nil
}
