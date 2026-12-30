package settings

// Sensitivity 决定出口有多大的问题才换。只提供几档，因为这些数值互相关联，单独改一个容易变成来回切换，或者一直不换。
type Sensitivity string

const (
	SensitivityHigh     Sensitivity = "sensitive"
	SensitivityStandard Sensitivity = "standard"
	SensitivityLow      Sensitivity = "stable"
)

func (sensitivity Sensitivity) IsKnown() bool {
	return sensitivity == SensitivityHigh || sensitivity == SensitivityStandard || sensitivity == SensitivityLow
}
