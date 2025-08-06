export interface InstallationEntry {
  name: string;
  path: string;
  icon?: string;
  args?: string;
}

export interface Config {
  [region: string]: InstallationEntry[];
}

export interface WindowState {
  x: number;
  y: number;
  width: number;
  height: number;
}

export interface Settings {
  configPath: string;
  window: WindowState;
  minimizeToTrayOnClose: boolean;
}