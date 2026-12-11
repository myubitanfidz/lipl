import type {
  ActionResult,
  AppConfig,
  CreateProjectRequest,
  CreateProjectResult,
  DashboardState,
  DatabaseInfo,
  DatabaseOverview,
  HealthReport,
  LogContent,
  LogSource,
  ModulesState,
  PHPQuickConfig,
  PortConflictInfo,
  PortStatus,
  Project,
  ProjectSyncResult,
  SSLStatus,
  SettingsPayload,
  SettingsResult,
  SetupReport,
  ShareProvider,
  ShareStatus,
  TunnelInfo,
  UpdateApplyResult,
  UpdateCheckResult,
  ZipInstallResult,
  ZipPackageInfo,
} from "../types/havenamp";

export const HAVENAMP_EVENT_PREFIX = "havenamp:";
export const HAVENAMP_STORAGE_PREFIX = "havenamp_";

interface WailsAppBindings {
  GetAppVersion(): Promise<string>;
  GetDashboardState(): Promise<DashboardState>;
  CheckForUpdates(): Promise<UpdateCheckResult>;
  ApplyUpdateAsset(assetName: string, downloadUrl: string): Promise<UpdateApplyResult>;
  RunFirstTimeSetup(): Promise<SetupReport>;
  StartAllServices(): Promise<ActionResult>;
  StopAllServices(): Promise<ActionResult>;
  StartService(serviceId: string): Promise<void>;
  StopService(serviceId: string): Promise<void>;
  ReloadService(serviceId: string): Promise<void>;
  SetMinimizeToTray(enabled: boolean): Promise<void>;
  QuitApp(): Promise<void>;
  GetSettings(): Promise<AppConfig>;
  UpdateSettings(payload: SettingsPayload): Promise<SettingsResult>;
  ResetDefaultSettings(): Promise<SettingsResult>;
  RunHealthCheck(): Promise<HealthReport>;
  GetShareStatus(): Promise<ShareStatus>;
  SetShareProvider(provider: ShareProvider): Promise<ShareStatus>;
  DownloadCloudflared(): Promise<ShareStatus>;
  DownloadNgrok(): Promise<ShareStatus>;
  SaveNgrokAuthToken(token: string): Promise<ShareStatus>;
  StartProjectShare(projectId: string): Promise<TunnelInfo>;
  StartProjectShareWithProvider(projectId: string, provider: ShareProvider): Promise<TunnelInfo>;
  StopProjectShare(projectId: string): Promise<void>;
  StopAllShares(): Promise<void>;
  OpenExternalURL(rawUrl: string): Promise<void>;
  GetSSLStatus(): Promise<SSLStatus>;
  TrustLocalRootCA(): Promise<SSLStatus>;
  ToggleProjectSSL(id: string, enabled: boolean): Promise<ProjectSyncResult>;
  ListProjects(): Promise<Project[]>;
  PickFolderDialog(title: string): Promise<string>;
  PickSQLFileDialog(title: string): Promise<string>;
  PickZipFileDialog(title: string): Promise<string>;
  SaveSQLFileDialog(defaultFilename: string): Promise<string>;
  InspectBinaryZip(zipPath: string): Promise<ZipPackageInfo>;
  InstallBinaryZip(zipPath: string, activateAfterInstall: boolean): Promise<ZipInstallResult>;
  AddProject(rootPath: string, customDomain: string): Promise<ProjectSyncResult>;
  RelocateProject(id: string, newRootPath: string): Promise<ProjectSyncResult>;
  RemoveProject(id: string): Promise<ProjectSyncResult>;
  SyncAllVHostsAndHosts(): Promise<ProjectSyncResult>;
  OpenProjectInBrowser(domain: string): Promise<void>;
  OpenAdminer(): Promise<ActionResult>;
  ListDatabases(): Promise<DatabaseInfo[]>;
  CreateDatabase(name: string): Promise<void>;
  DropDatabase(name: string): Promise<void>;
  ImportDatabaseSQL(dbName: string, sqlFilePath: string): Promise<void>;
  ExportDatabaseSQL(dbName: string, outFilePath: string): Promise<void>;
  OpenFolderInExplorer(path: string): Promise<void>;
  OpenRuntimeFolder(): Promise<void>;
  OpenTerminal(): Promise<void>;
  GetDatabaseInfo(): Promise<DatabaseOverview>;
  GetModulesState(): Promise<ModulesState>;
  SwitchPHPVersion(versionName: string): Promise<void>;
  TogglePHPExtension(extName: string, enabled: boolean): Promise<void>;
  GetLogSources(): Promise<LogSource[]>;
  ReadLog(sourceId: string, maxLines: number): Promise<LogContent>;
  ClearLog(sourceId: string): Promise<void>;
  InspectCorePorts(): Promise<PortStatus[]>;
  FreeConflictingPort(port: number): Promise<void>;
  OpenProjectTerminal(projectPath: string): Promise<void>;
  OpenProjectInVSCode(projectPath: string): Promise<void>;
  GetPHPQuickConfig(): Promise<PHPQuickConfig>;
  UpdatePHPQuickConfig(input: PHPQuickConfig): Promise<PHPQuickConfig>;
  GetPortConflicts(): Promise<PortConflictInfo[]>;
  SwitchToSafePorts(): Promise<SettingsResult>;
  IsRootCATrusted(): Promise<boolean>;
  GetDefaultProjectsDir(): Promise<string>;
  CreateProject(req: CreateProjectRequest): Promise<CreateProjectResult>;
  CancelProjectCreate(): Promise<void>;
}

interface WailsRuntime {
  EventsOnMultiple?: (
    eventName: string,
    callback: (...args: unknown[]) => void,
    maxCallbacks: number
  ) => () => void;
  EventsOn?: (eventName: string, callback: (...args: unknown[]) => void) => () => void;
}

declare global {
  interface Window {
    go?: {
      main?: {
        App?: WailsAppBindings;
      };
    };
    runtime?: WailsRuntime;
  }
}

function getApp(): WailsAppBindings {
  const app = window.go?.main?.App;
  if (!app) {
    throw new Error("Binding backend Wails tidak tersedia. Jalankan aplikasi lewat wails dev atau HavenAMP.exe.");
  }
  return app;
}

export const havenampApi: WailsAppBindings = {
  GetAppVersion: () => getApp().GetAppVersion(),
  GetDashboardState: () => getApp().GetDashboardState(),
  CheckForUpdates: () => getApp().CheckForUpdates(),
  ApplyUpdateAsset: (assetName, downloadUrl) => getApp().ApplyUpdateAsset(assetName, downloadUrl),
  RunFirstTimeSetup: () => getApp().RunFirstTimeSetup(),
  StartAllServices: () => getApp().StartAllServices(),
  StopAllServices: () => getApp().StopAllServices(),
  StartService: (id) => getApp().StartService(id),
  StopService: (id) => getApp().StopService(id),
  ReloadService: (id) => getApp().ReloadService(id),
  SetMinimizeToTray: (enabled) => getApp().SetMinimizeToTray(enabled),
  QuitApp: () => getApp().QuitApp(),
  GetSettings: () => getApp().GetSettings(),
  UpdateSettings: (payload) => getApp().UpdateSettings(payload),
  ResetDefaultSettings: () => getApp().ResetDefaultSettings(),
  RunHealthCheck: () => getApp().RunHealthCheck(),
  GetShareStatus: () => getApp().GetShareStatus(),
  SetShareProvider: (provider) => getApp().SetShareProvider(provider),
  DownloadCloudflared: () => getApp().DownloadCloudflared(),
  DownloadNgrok: () => getApp().DownloadNgrok(),
  SaveNgrokAuthToken: (token) => getApp().SaveNgrokAuthToken(token),
  StartProjectShare: (projectId) => getApp().StartProjectShare(projectId),
  StartProjectShareWithProvider: (projectId, provider) =>
    getApp().StartProjectShareWithProvider(projectId, provider),
  StopProjectShare: (projectId) => getApp().StopProjectShare(projectId),
  StopAllShares: () => getApp().StopAllShares(),
  OpenExternalURL: (rawUrl) => getApp().OpenExternalURL(rawUrl),
  GetSSLStatus: () => getApp().GetSSLStatus(),
  TrustLocalRootCA: () => getApp().TrustLocalRootCA(),
  ToggleProjectSSL: (id, enabled) => getApp().ToggleProjectSSL(id, enabled),
  ListProjects: () => getApp().ListProjects(),
  PickFolderDialog: (title) => getApp().PickFolderDialog(title),
  PickSQLFileDialog: (title) => getApp().PickSQLFileDialog(title),
  PickZipFileDialog: (title) => getApp().PickZipFileDialog(title),
  SaveSQLFileDialog: (defaultFilename) => getApp().SaveSQLFileDialog(defaultFilename),
  InspectBinaryZip: (zipPath) => getApp().InspectBinaryZip(zipPath),
  InstallBinaryZip: (zipPath, activateAfterInstall) =>
    getApp().InstallBinaryZip(zipPath, activateAfterInstall),
  AddProject: (rootPath, customDomain) => getApp().AddProject(rootPath, customDomain),
  RelocateProject: (id, newRootPath) => getApp().RelocateProject(id, newRootPath),
  RemoveProject: (id) => getApp().RemoveProject(id),
  SyncAllVHostsAndHosts: () => getApp().SyncAllVHostsAndHosts(),
  OpenProjectInBrowser: (domain) => getApp().OpenProjectInBrowser(domain),
  OpenAdminer: () => getApp().OpenAdminer(),
  ListDatabases: () => getApp().ListDatabases(),
  CreateDatabase: (name) => getApp().CreateDatabase(name),
  DropDatabase: (name) => getApp().DropDatabase(name),
  ImportDatabaseSQL: (dbName, sqlFilePath) => getApp().ImportDatabaseSQL(dbName, sqlFilePath),
  ExportDatabaseSQL: (dbName, outFilePath) => getApp().ExportDatabaseSQL(dbName, outFilePath),
  OpenFolderInExplorer: (path) => getApp().OpenFolderInExplorer(path),
  OpenRuntimeFolder: () => getApp().OpenRuntimeFolder(),
  OpenTerminal: () => getApp().OpenTerminal(),
  GetDatabaseInfo: () => getApp().GetDatabaseInfo(),
  GetModulesState: () => getApp().GetModulesState(),
  SwitchPHPVersion: (versionName) => getApp().SwitchPHPVersion(versionName),
  TogglePHPExtension: (extName, enabled) => getApp().TogglePHPExtension(extName, enabled),
  GetLogSources: () => getApp().GetLogSources(),
  ReadLog: (sourceId, maxLines) => getApp().ReadLog(sourceId, maxLines),
  ClearLog: (sourceId) => getApp().ClearLog(sourceId),
  InspectCorePorts: () => getApp().InspectCorePorts(),
  FreeConflictingPort: (port) => getApp().FreeConflictingPort(port),
  OpenProjectTerminal: (projectPath) => getApp().OpenProjectTerminal(projectPath),
  OpenProjectInVSCode: (projectPath) => getApp().OpenProjectInVSCode(projectPath),
  GetPHPQuickConfig: () => getApp().GetPHPQuickConfig(),
  UpdatePHPQuickConfig: (input) => getApp().UpdatePHPQuickConfig(input),
  GetPortConflicts: () => getApp().GetPortConflicts(),
  SwitchToSafePorts: () => getApp().SwitchToSafePorts(),
  IsRootCATrusted: () => getApp().IsRootCATrusted(),
  GetDefaultProjectsDir: () => getApp().GetDefaultProjectsDir(),
  CreateProject: (req) => getApp().CreateProject(req),
  CancelProjectCreate: () => getApp().CancelProjectCreate(),
};

export function subscribeWailsEvent<T>(eventName: string, handler: (payload: T) => void): () => void {
  const rt = window.runtime;
  if (!rt) {
    return () => {};
  }

  const wrapped = (...args: unknown[]) => {
    handler(args[0] as T);
  };

  if (typeof rt.EventsOnMultiple === "function") {
    return rt.EventsOnMultiple(eventName, wrapped, -1);
  }
  if (typeof rt.EventsOn === "function") {
    return rt.EventsOn(eventName, wrapped);
  }
  return () => {};
}

export function formatError(err: unknown): string {
  if (err instanceof Error) {
    return err.message;
  }
  if (typeof err === "string") {
    return err;
  }
  return "Terjadi kesalahan yang tidak diketahui";
}