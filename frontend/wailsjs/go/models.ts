export namespace config {
	
	export class PortsConfig {
	    http: number;
	    https: number;
	    mysql: number;
	    phpCgiBase: number;
	
	    static createFrom(source: any = {}) {
	        return new PortsConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.http = source["http"];
	        this.https = source["https"];
	        this.mysql = source["mysql"];
	        this.phpCgiBase = source["phpCgiBase"];
	    }
	}
	export class AppConfig {
	    version: string;
	    firstRunCompleted: boolean;
	    activeWebServer: string;
	    activePhpVersion: string;
	    ports: PortsConfig;
	    phpPoolWorkers: number;
	    syncUserPath: boolean;
	    minimizeToTray: boolean;
	
	    static createFrom(source: any = {}) {
	        return new AppConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.firstRunCompleted = source["firstRunCompleted"];
	        this.activeWebServer = source["activeWebServer"];
	        this.activePhpVersion = source["activePhpVersion"];
	        this.ports = this.convertValues(source["ports"], PortsConfig);
	        this.phpPoolWorkers = source["phpPoolWorkers"];
	        this.syncUserPath = source["syncUserPath"];
	        this.minimizeToTray = source["minimizeToTray"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace core {
	
	export class PortStatus {
	    port: number;
	    inUse: boolean;
	    pid?: number;
	    processName?: string;
	    localAddr?: string;
	
	    static createFrom(source: any = {}) {
	        return new PortStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.port = source["port"];
	        this.inUse = source["inUse"];
	        this.pid = source["pid"];
	        this.processName = source["processName"];
	        this.localAddr = source["localAddr"];
	    }
	}

}

export namespace drivers {
	
	export class ServiceStatus {
	    id: string;
	    name: string;
	    installed: boolean;
	    running: boolean;
	    port: number;
	    pids: number[];
	    lastError?: string;
	
	    static createFrom(source: any = {}) {
	        return new ServiceStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.installed = source["installed"];
	        this.running = source["running"];
	        this.port = source["port"];
	        this.pids = source["pids"];
	        this.lastError = source["lastError"];
	    }
	}

}

export namespace main {
	
	export class ActionResult {
	    success: boolean;
	    message: string;
	    warnings?: string[];
	
	    static createFrom(source: any = {}) {
	        return new ActionResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.success = source["success"];
	        this.message = source["message"];
	        this.warnings = source["warnings"];
	    }
	}
	export class DashboardState {
	    runtimeRoot: string;
	    config: config.AppConfig;
	    services: drivers.ServiceStatus[];
	    projectCount: number;
	    missingBinaries: string[];
	    helperAvailable: boolean;
	    ready: boolean;
	
	    static createFrom(source: any = {}) {
	        return new DashboardState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.runtimeRoot = source["runtimeRoot"];
	        this.config = this.convertValues(source["config"], config.AppConfig);
	        this.services = this.convertValues(source["services"], drivers.ServiceStatus);
	        this.projectCount = source["projectCount"];
	        this.missingBinaries = source["missingBinaries"];
	        this.helperAvailable = source["helperAvailable"];
	        this.ready = source["ready"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class DatabaseOverview {
	    mysql: drivers.ServiceStatus;
	    host: string;
	    port: number;
	    defaultUser: string;
	    dataDir: string;
	    adminerAvailable: boolean;
	    adminerPath: string;
	
	    static createFrom(source: any = {}) {
	        return new DatabaseOverview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mysql = this.convertValues(source["mysql"], drivers.ServiceStatus);
	        this.host = source["host"];
	        this.port = source["port"];
	        this.defaultUser = source["defaultUser"];
	        this.dataDir = source["dataDir"];
	        this.adminerAvailable = source["adminerAvailable"];
	        this.adminerPath = source["adminerPath"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class LogContent {
	    sourceId: string;
	    path: string;
	    lines: string[];
	
	    static createFrom(source: any = {}) {
	        return new LogContent(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sourceId = source["sourceId"];
	        this.path = source["path"];
	        this.lines = source["lines"];
	    }
	}
	export class LogSource {
	    id: string;
	    label: string;
	    path: string;
	
	    static createFrom(source: any = {}) {
	        return new LogSource(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.label = source["label"];
	        this.path = source["path"];
	    }
	}
	export class ModuleCard {
	    id: string;
	    name: string;
	    category: string;
	    installed: boolean;
	    active: boolean;
	    comingSoon: boolean;
	    description: string;
	    binaryPath: string;
	
	    static createFrom(source: any = {}) {
	        return new ModuleCard(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.category = source["category"];
	        this.installed = source["installed"];
	        this.active = source["active"];
	        this.comingSoon = source["comingSoon"];
	        this.description = source["description"];
	        this.binaryPath = source["binaryPath"];
	    }
	}
	export class ModulesState {
	    activePhpVersion: string;
	    phpIniPath: string;
	    phpVersions: sys.PHPVersion[];
	    phpExtensions: sys.PHPExtension[];
	    modules: ModuleCard[];
	
	    static createFrom(source: any = {}) {
	        return new ModulesState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.activePhpVersion = source["activePhpVersion"];
	        this.phpIniPath = source["phpIniPath"];
	        this.phpVersions = this.convertValues(source["phpVersions"], sys.PHPVersion);
	        this.phpExtensions = this.convertValues(source["phpExtensions"], sys.PHPExtension);
	        this.modules = this.convertValues(source["modules"], ModuleCard);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}
	export class ProjectSyncResult {
	    project?: vhost.Project;
	    projects: vhost.Project[];
	    hostsSynced: boolean;
	    nginxReloaded: boolean;
	    warning?: string;
	
	    static createFrom(source: any = {}) {
	        return new ProjectSyncResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.project = this.convertValues(source["project"], vhost.Project);
	        this.projects = this.convertValues(source["projects"], vhost.Project);
	        this.hostsSynced = source["hostsSynced"];
	        this.nginxReloaded = source["nginxReloaded"];
	        this.warning = source["warning"];
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace setup {
	
	export class StepResult {
	    key: string;
	    title: string;
	    status: string;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new StepResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.title = source["title"];
	        this.status = source["status"];
	        this.message = source["message"];
	    }
	}
	export class Report {
	    ready: boolean;
	    config: config.AppConfig;
	    missingBinaries: string[];
	    steps: StepResult[];
	
	    static createFrom(source: any = {}) {
	        return new Report(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ready = source["ready"];
	        this.config = this.convertValues(source["config"], config.AppConfig);
	        this.missingBinaries = source["missingBinaries"];
	        this.steps = this.convertValues(source["steps"], StepResult);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

export namespace sys {
	
	export class PHPExtension {
	    name: string;
	    enabled: boolean;
	    zend: boolean;
	    available: boolean;
	    lineNumber?: number;
	
	    static createFrom(source: any = {}) {
	        return new PHPExtension(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.enabled = source["enabled"];
	        this.zend = source["zend"];
	        this.available = source["available"];
	        this.lineNumber = source["lineNumber"];
	    }
	}
	export class PHPVersion {
	    name: string;
	    path: string;
	    hasCgi: boolean;
	    hasCli: boolean;
	    active: boolean;
	
	    static createFrom(source: any = {}) {
	        return new PHPVersion(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.hasCgi = source["hasCgi"];
	        this.hasCli = source["hasCli"];
	        this.active = source["active"];
	    }
	}

}

export namespace vhost {
	
	export class Project {
	    id: string;
	    name: string;
	    domain: string;
	    rootPath: string;
	    documentRoot: string;
	    framework: string;
	    sslEnabled: boolean;
	    autoManaged: boolean;
	    // Go type: time
	    createdAt: any;
	    // Go type: time
	    updatedAt: any;
	
	    static createFrom(source: any = {}) {
	        return new Project(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.domain = source["domain"];
	        this.rootPath = source["rootPath"];
	        this.documentRoot = source["documentRoot"];
	        this.framework = source["framework"];
	        this.sslEnabled = source["sslEnabled"];
	        this.autoManaged = source["autoManaged"];
	        this.createdAt = this.convertValues(source["createdAt"], null);
	        this.updatedAt = this.convertValues(source["updatedAt"], null);
	    }
	
		convertValues(a: any, classs: any, asMap: boolean = false): any {
		    if (!a) {
		        return a;
		    }
		    if (a.slice && a.map) {
		        return (a as any[]).map(elem => this.convertValues(elem, classs));
		    } else if ("object" === typeof a) {
		        if (asMap) {
		            for (const key of Object.keys(a)) {
		                a[key] = new classs(a[key]);
		            }
		            return a;
		        }
		        return new classs(a);
		    }
		    return a;
		}
	}

}

