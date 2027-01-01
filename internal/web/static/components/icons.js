import { html } from "../vendor/htm_preact.js";

const drawings = {
  overview: "M4 4h7v8H4zM13 4h7v5h-7zM13 12h7v8h-7zM4 15h7v5H4z",
  outlets: "M12 7v4M12 11H5.5v4M12 11h6.500v4M9.500 3h5v4h-5zM3 15h5v5H3zM16 15h5v5h-5zM12 11v4M9.500 15h5v5h-5z",
  connections: "M4 8h15M15.500 4.500 19 8l-3.500 3.500M20 16H5M8.500 12.500 5 16l3.500 3.500",
  rules: "M5 4v16M5 8h7a4 4 0 0 1 4 4v0M5 16h14M13.500 9.500 16 12l2.500-2.500M16.500 13.500 19 16l-2.500 2.500",
  privacy: "M12 3.500 5 6v5.500c0 4.300 2.900 7.600 7 9 4.100-1.400 7-4.700 7-9V6zM9 12l2.200 2.200L15.200 10",
  records: "M9 6h11M9 12h11M9 18h11M4.500 6h.01M4.500 12h.01M4.500 18h.01",
  settings: "M4 7h7M17 7h3M4 17h3M13 17h7M14 4.500a2.500 2.500 0 1 0 0 5 2.500 2.500 0 0 0 0-5zM10 14.500a2.500 2.500 0 1 0 0 5 2.500 2.500 0 0 0 0-5z",
  refresh: "M20 11a8 8 0 0 0-14.300-4L4 9M4 4v5h5M4 13a8 8 0 0 0 14.300 4L20 15M20 20v-5h-5",
  copy: "M9 9h11v11H9zM15 9V4H4v11h5",
  done: "m5 12.500 4.500 4.500L19 7.500",
  close: "M6 6l12 12M18 6 6 18",
  pause: "M8.500 5v14M15.500 5v14",
  resume: "M7 4.500v15l12-7.500z",
  system: "M4 5h16v11H4zM9 20h6M12 16v4",
  light: "M12 8a4 4 0 1 0 0 8 4 4 0 0 0 0-8zM12 2.500v2M12 19.500v2M2.500 12h2M19.500 12h2M5.300 5.300l1.400 1.400M17.300 17.300l1.400 1.400M18.700 5.300l-1.400 1.400M6.700 17.300l-1.400 1.400",
  dark: "M20 14.500A8.500 8.500 0 0 1 9.500 4a8.500 8.500 0 1 0 10.500 10.500z",
  download: "M12 4v15M5.500 12.500 12 19l6.500-6.500",
  upload: "M12 20V5M5.500 11.500 12 5l6.500 6.500",
};

export function Icon({ name }) {
  return html`<svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><path d=${drawings[name]} /></svg>`;
}
