export namespace main {

	export class ActivityStatsAgent {
	    agent: string;
	    observedMs: number;
	    busyMs: number;
	    waitingMs: number;
	    idleMs: number;
	    waitingEvents: number;
	    sharePercent: number;

	    static createFrom(source: any = {}) {
	        return new ActivityStatsAgent(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.agent = source["agent"];
	        this.observedMs = source["observedMs"];
	        this.busyMs = source["busyMs"];
	        this.waitingMs = source["waitingMs"];
	        this.idleMs = source["idleMs"];
	        this.waitingEvents = source["waitingEvents"];
	        this.sharePercent = source["sharePercent"];
	    }
	}
	export class ActivityStatsDay {
	    date: string;
	    busyMs: number;
	    waitingMs: number;
	    idleMs: number;

	    static createFrom(source: any = {}) {
	        return new ActivityStatsDay(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.date = source["date"];
	        this.busyMs = source["busyMs"];
	        this.waitingMs = source["waitingMs"];
	        this.idleMs = source["idleMs"];
	    }
	}
	export class ActivityStatsSession {
	    sessionId: string;
	    sessionName: string;
	    agents: string;
	    observedMs: number;
	    busyMs: number;
	    waitingMs: number;
	    idleMs: number;
	    waitingEvents: number;

	    static createFrom(source: any = {}) {
	        return new ActivityStatsSession(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionId = source["sessionId"];
	        this.sessionName = source["sessionName"];
	        this.agents = source["agents"];
	        this.observedMs = source["observedMs"];
	        this.busyMs = source["busyMs"];
	        this.waitingMs = source["waitingMs"];
	        this.idleMs = source["idleMs"];
	        this.waitingEvents = source["waitingEvents"];
	    }
	}
	export class ActivityStatsSummary {
	    observedMs: number;
	    busyMs: number;
	    waitingMs: number;
	    idleMs: number;
	    waitingEvents: number;
	    busyPercent: number;

	    static createFrom(source: any = {}) {
	        return new ActivityStatsSummary(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.observedMs = source["observedMs"];
	        this.busyMs = source["busyMs"];
	        this.waitingMs = source["waitingMs"];
	        this.idleMs = source["idleMs"];
	        this.waitingEvents = source["waitingEvents"];
	        this.busyPercent = source["busyPercent"];
	    }
	}
	export class AgentInfo {
	    type: string;
	    name: string;
	    icon: string;
	    supportsResume: boolean;
	    supportsAutoYes: boolean;
	    supportsFork: boolean;
	    installed: boolean;
	    installUrl?: string;

	    static createFrom(source: any = {}) {
	        return new AgentInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.type = source["type"];
	        this.name = source["name"];
	        this.icon = source["icon"];
	        this.supportsResume = source["supportsResume"];
	        this.supportsAutoYes = source["supportsAutoYes"];
	        this.supportsFork = source["supportsFork"];
	        this.installed = source["installed"];
	        this.installUrl = source["installUrl"];
	    }
	}
	export class AgentSessionInfo {
	    id: string;
	    displayName: string;
	    path: string;
	    timestamp: string;

	    static createFrom(source: any = {}) {
	        return new AgentSessionInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.displayName = source["displayName"];
	        this.path = source["path"];
	        this.timestamp = source["timestamp"];
	    }
	}
	export class AppLog {
	    path: string;
	    lines: string[];
	    truncated: boolean;
	    missing: boolean;

	    static createFrom(source: any = {}) {
	        return new AppLog(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.lines = source["lines"];
	        this.truncated = source["truncated"];
	        this.missing = source["missing"];
	    }
	}
	export class BackgroundAgentInfo {
	    id: string;
	    sessionId: string;
	    pid: number;
	    cwd: string;
	    name: string;
	    status: string;
	    startedAt: number;

	    static createFrom(source: any = {}) {
	        return new BackgroundAgentInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.sessionId = source["sessionId"];
	        this.pid = source["pid"];
	        this.cwd = source["cwd"];
	        this.name = source["name"];
	        this.status = source["status"];
	        this.startedAt = source["startedAt"];
	    }
	}
	export class BackupInfo {
	    id: string;
	    createdAt: string;
	    size: number;

	    static createFrom(source: any = {}) {
	        return new BackupInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.createdAt = source["createdAt"];
	        this.size = source["size"];
	    }
	}
	export class Checkpoint {
	    id: string;
	    hash: string;
	    shortHash: string;
	    created: string;
	    label: string;
	    kind: string;
	    restoredFrom?: string;
	    session?: string;
	    files: number;
	    insertions: number;
	    deletions: number;
	    statsKnown: boolean;

	    static createFrom(source: any = {}) {
	        return new Checkpoint(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.hash = source["hash"];
	        this.shortHash = source["shortHash"];
	        this.created = source["created"];
	        this.label = source["label"];
	        this.kind = source["kind"];
	        this.restoredFrom = source["restoredFrom"];
	        this.session = source["session"];
	        this.files = source["files"];
	        this.insertions = source["insertions"];
	        this.deletions = source["deletions"];
	        this.statsKnown = source["statsKnown"];
	    }
	}
	export class CheckpointCleanupRule {
	    olderThanDays: number;
	    beforeRestoreOnly: boolean;

	    static createFrom(source: any = {}) {
	        return new CheckpointCleanupRule(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.olderThanDays = source["olderThanDays"];
	        this.beforeRestoreOnly = source["beforeRestoreOnly"];
	    }
	}
	export class CheckpointList {
	    root: string;
	    checkpoints: Checkpoint[];

	    static createFrom(source: any = {}) {
	        return new CheckpointList(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.root = source["root"];
	        this.checkpoints = this.convertValues(source["checkpoints"], Checkpoint);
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
	export class CheckpointRestoreResult {
	    before: Checkpoint;
	    written: number;
	    removed: number;

	    static createFrom(source: any = {}) {
	        return new CheckpointRestoreResult(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.before = this.convertValues(source["before"], Checkpoint);
	        this.written = source["written"];
	        this.removed = source["removed"];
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
	export class CheckpointTarget {
	    id: string;
	    hash: string;

	    static createFrom(source: any = {}) {
	        return new CheckpointTarget(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.hash = source["hash"];
	    }
	}
	export class ClaudeUsageWindow {
	    utilization: number;
	    resetsAt: string;

	    static createFrom(source: any = {}) {
	        return new ClaudeUsageWindow(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.utilization = source["utilization"];
	        this.resetsAt = source["resetsAt"];
	    }
	}
	export class ClaudeUsageInfo {
	    available: boolean;
	    fiveHour: ClaudeUsageWindow;
	    sevenDay: ClaudeUsageWindow;
	    sevenDaySonnet: ClaudeUsageWindow;
	    sevenDayOpus: ClaudeUsageWindow;
	    fetchedAt: string;
	    error?: string;

	    static createFrom(source: any = {}) {
	        return new ClaudeUsageInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.available = source["available"];
	        this.fiveHour = this.convertValues(source["fiveHour"], ClaudeUsageWindow);
	        this.sevenDay = this.convertValues(source["sevenDay"], ClaudeUsageWindow);
	        this.sevenDaySonnet = this.convertValues(source["sevenDaySonnet"], ClaudeUsageWindow);
	        this.sevenDayOpus = this.convertValues(source["sevenDayOpus"], ClaudeUsageWindow);
	        this.fetchedAt = source["fetchedAt"];
	        this.error = source["error"];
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

	export class CodexUsageWindow {
	    usedPercent: number;
	    windowMinutes: number;
	    resetsAt: number;

	    static createFrom(source: any = {}) {
	        return new CodexUsageWindow(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.usedPercent = source["usedPercent"];
	        this.windowMinutes = source["windowMinutes"];
	        this.resetsAt = source["resetsAt"];
	    }
	}
	export class CodexUsageInfo {
	    available: boolean;
	    primary?: CodexUsageWindow;
	    secondary?: CodexUsageWindow;
	    planType?: string;
	    snapshotAt?: string;
	    error?: string;

	    static createFrom(source: any = {}) {
	        return new CodexUsageInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.available = source["available"];
	        this.primary = this.convertValues(source["primary"], CodexUsageWindow);
	        this.secondary = this.convertValues(source["secondary"], CodexUsageWindow);
	        this.planType = source["planType"];
	        this.snapshotAt = source["snapshotAt"];
	        this.error = source["error"];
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

	export class CommandGroupInfo {
	    id: string;
	    name: string;
	    order: number;

	    static createFrom(source: any = {}) {
	        return new CommandGroupInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.order = source["order"];
	    }
	}
	export class SavedCommandInfo {
	    id: string;
	    name: string;
	    command: string;
	    description: string;
	    groupId: string;
	    sendEnter: boolean;
	    runIn: string;
	    projectOnly: boolean;
	    useCount: number;
	    placeholders: session.Placeholder[];

	    static createFrom(source: any = {}) {
	        return new SavedCommandInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.command = source["command"];
	        this.description = source["description"];
	        this.groupId = source["groupId"];
	        this.sendEnter = source["sendEnter"];
	        this.runIn = source["runIn"];
	        this.projectOnly = source["projectOnly"];
	        this.useCount = source["useCount"];
	        this.placeholders = this.convertValues(source["placeholders"], session.Placeholder);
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
	export class CommandLibraryInfo {
	    commands: SavedCommandInfo[];
	    groups: CommandGroupInfo[];

	    static createFrom(source: any = {}) {
	        return new CommandLibraryInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.commands = this.convertValues(source["commands"], SavedCommandInfo);
	        this.groups = this.convertValues(source["groups"], CommandGroupInfo);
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
	export class ConnectionTestResult {
	    steps: remote.CheckStep[];
	    hostKey: string;
	    hostKeyIsNew: boolean;
	    hostKeyChanged: boolean;
	    needsPassphrase: boolean;
	    needsPassword: boolean;
	    ok: boolean;
	    suggestedExtraPath?: string;

	    static createFrom(source: any = {}) {
	        return new ConnectionTestResult(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.steps = this.convertValues(source["steps"], remote.CheckStep);
	        this.hostKey = source["hostKey"];
	        this.hostKeyIsNew = source["hostKeyIsNew"];
	        this.hostKeyChanged = source["hostKeyChanged"];
	        this.needsPassphrase = source["needsPassphrase"];
	        this.needsPassword = source["needsPassword"];
	        this.ok = source["ok"];
	        this.suggestedExtraPath = source["suggestedExtraPath"];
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
	export class DeletedSubtaskSnapshot {
	    id: string;
	    title: string;
	    description?: string;
	    status?: string;
	    details?: string;
	    done?: boolean;
	    createdAt?: string;
	    dependencies?: string[];
	    parentId?: string;
	    testStrategy?: string;
	    rawJson?: string;

	    static createFrom(source: any = {}) {
	        return new DeletedSubtaskSnapshot(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.description = source["description"];
	        this.status = source["status"];
	        this.details = source["details"];
	        this.done = source["done"];
	        this.createdAt = source["createdAt"];
	        this.dependencies = source["dependencies"];
	        this.parentId = source["parentId"];
	        this.testStrategy = source["testStrategy"];
	        this.rawJson = source["rawJson"];
	    }
	}
	export class DeletedTaskSnapshot {
	    id: string;
	    title: string;
	    description: string;
	    details?: string;
	    status: string;
	    priority: string;
	    tags: string[];
	    subtasks: DeletedSubtaskSnapshot[];
	    dependencies: string[];
	    complexity?: number;
	    createdAt?: string;
	    updatedAt?: string;
	    completedAt?: string;
	    dueAt?: string;
	    sessionId?: string;
	    tabId?: string;
	    testStrategy?: string;
	    rawJson?: string;

	    static createFrom(source: any = {}) {
	        return new DeletedTaskSnapshot(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.description = source["description"];
	        this.details = source["details"];
	        this.status = source["status"];
	        this.priority = source["priority"];
	        this.tags = source["tags"];
	        this.subtasks = this.convertValues(source["subtasks"], DeletedSubtaskSnapshot);
	        this.dependencies = source["dependencies"];
	        this.complexity = source["complexity"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	        this.completedAt = source["completedAt"];
	        this.dueAt = source["dueAt"];
	        this.sessionId = source["sessionId"];
	        this.tabId = source["tabId"];
	        this.testStrategy = source["testStrategy"];
	        this.rawJson = source["rawJson"];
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
	export class DictationSettings {
	    enabled: boolean;
	    googleApiKey: string;
	    language: string;
	    mode: string;
	    hotkeyCtrl: boolean;
	    hotkeyAlt: boolean;
	    hotkeyShift: boolean;
	    hotkeyKey: string;
	    muteOutputDuringRecording: boolean;
	    autoStopOnSilence: boolean;
	    silenceThreshold: number;
	    silenceDuration: number;
	    enableLogging: boolean;
	    enableDebugLogging: boolean;
	    inputDevice: string;
	    bufferMode: boolean;
	    bufferCloseOnSend: boolean;

	    static createFrom(source: any = {}) {
	        return new DictationSettings(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.googleApiKey = source["googleApiKey"];
	        this.language = source["language"];
	        this.mode = source["mode"];
	        this.hotkeyCtrl = source["hotkeyCtrl"];
	        this.hotkeyAlt = source["hotkeyAlt"];
	        this.hotkeyShift = source["hotkeyShift"];
	        this.hotkeyKey = source["hotkeyKey"];
	        this.muteOutputDuringRecording = source["muteOutputDuringRecording"];
	        this.autoStopOnSilence = source["autoStopOnSilence"];
	        this.silenceThreshold = source["silenceThreshold"];
	        this.silenceDuration = source["silenceDuration"];
	        this.enableLogging = source["enableLogging"];
	        this.enableDebugLogging = source["enableDebugLogging"];
	        this.inputDevice = source["inputDevice"];
	        this.bufferMode = source["bufferMode"];
	        this.bufferCloseOnSend = source["bufferCloseOnSend"];
	    }
	}
	export class DiffData {
	    content: string;
	    added: number;
	    removed: number;

	    static createFrom(source: any = {}) {
	        return new DiffData(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.content = source["content"];
	        this.added = source["added"];
	        this.removed = source["removed"];
	    }
	}
	export class DiffFolder {
	    path: string;
	    tabDir: string;
	    custom: boolean;
	    scope: string;
	    serverId: string;

	    static createFrom(source: any = {}) {
	        return new DiffFolder(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.tabDir = source["tabDir"];
	        this.custom = source["custom"];
	        this.scope = source["scope"];
	        this.serverId = source["serverId"];
	    }
	}
	export class DiffHiddenRules {
	    repo: string;
	    rules: string[];

	    static createFrom(source: any = {}) {
	        return new DiffHiddenRules(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.repo = source["repo"];
	        this.rules = source["rules"];
	    }
	}
	export class DuplicateTab {
	    sessionId: string;
	    windowIdx: number;
	    place: number;

	    static createFrom(source: any = {}) {
	        return new DuplicateTab(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionId = source["sessionId"];
	        this.windowIdx = source["windowIdx"];
	        this.place = source["place"];
	    }
	}
	export class DuplicateConversation {
	    conversationId: string;
	    places: string[];
	    tabs: DuplicateTab[];

	    static createFrom(source: any = {}) {
	        return new DuplicateConversation(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.conversationId = source["conversationId"];
	        this.places = source["places"];
	        this.tabs = this.convertValues(source["tabs"], DuplicateTab);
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

	export class FeedbackLinks {
	    github: string;
	    email: string;
	    text: string;
	    truncated: boolean;

	    static createFrom(source: any = {}) {
	        return new FeedbackLinks(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.github = source["github"];
	        this.email = source["email"];
	        this.text = source["text"];
	        this.truncated = source["truncated"];
	    }
	}
	export class FeedbackReport {
	    kind: string;
	    summary: string;
	    detail: string;
	    includeSystem: boolean;

	    static createFrom(source: any = {}) {
	        return new FeedbackReport(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.summary = source["summary"];
	        this.detail = source["detail"];
	        this.includeSystem = source["includeSystem"];
	    }
	}
	export class ForkResult {
	    sessionId: string;

	    static createFrom(source: any = {}) {
	        return new ForkResult(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionId = source["sessionId"];
	    }
	}
	export class GeminiUsageInfo {
	    available: boolean;
	    usedPercent: number;
	    requestsToday: number;
	    dailyLimit: number;
	    tierLabel?: string;
	    account?: string;
	    resetsAt?: string;
	    error?: string;

	    static createFrom(source: any = {}) {
	        return new GeminiUsageInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.available = source["available"];
	        this.usedPercent = source["usedPercent"];
	        this.requestsToday = source["requestsToday"];
	        this.dailyLimit = source["dailyLimit"];
	        this.tierLabel = source["tierLabel"];
	        this.account = source["account"];
	        this.resetsAt = source["resetsAt"];
	        this.error = source["error"];
	    }
	}
	export class GitBranchEntry {
	    name: string;
	    hash: string;
	    committed: string;
	    current: boolean;
	    ahead: number;
	    behind: number;
	    tracking: boolean;
	    gone: boolean;

	    static createFrom(source: any = {}) {
	        return new GitBranchEntry(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.hash = source["hash"];
	        this.committed = source["committed"];
	        this.current = source["current"];
	        this.ahead = source["ahead"];
	        this.behind = source["behind"];
	        this.tracking = source["tracking"];
	        this.gone = source["gone"];
	    }
	}
	export class GitBranchInfo {
	    path: string;
	    repository: boolean;
	    branch: string;
	    upstream: string;
	    behind: number;
	    unpushed: number;
	    unpushedKnown: boolean;
	    onServer: boolean;
	    hasRemote: boolean;
	    merging: boolean;

	    static createFrom(source: any = {}) {
	        return new GitBranchInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.repository = source["repository"];
	        this.branch = source["branch"];
	        this.upstream = source["upstream"];
	        this.behind = source["behind"];
	        this.unpushed = source["unpushed"];
	        this.unpushedKnown = source["unpushedKnown"];
	        this.onServer = source["onServer"];
	        this.hasRemote = source["hasRemote"];
	        this.merging = source["merging"];
	    }
	}
	export class GitBranchList {
	    path: string;
	    repository: boolean;
	    branches: GitBranchEntry[];
	    total: number;
	    truncated: boolean;

	    static createFrom(source: any = {}) {
	        return new GitBranchList(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.repository = source["repository"];
	        this.branches = this.convertValues(source["branches"], GitBranchEntry);
	        this.total = source["total"];
	        this.truncated = source["truncated"];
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
	export class GitCommit {
	    hash: string;
	    shortHash: string;
	    subject: string;
	    body: string;
	    author: string;
	    email: string;
	    committed: string;
	    refs?: string[];
	    parents?: string[];
	    unpushed?: boolean;

	    static createFrom(source: any = {}) {
	        return new GitCommit(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hash = source["hash"];
	        this.shortHash = source["shortHash"];
	        this.subject = source["subject"];
	        this.body = source["body"];
	        this.author = source["author"];
	        this.email = source["email"];
	        this.committed = source["committed"];
	        this.refs = source["refs"];
	        this.parents = source["parents"];
	        this.unpushed = source["unpushed"];
	    }
	}
	export class GitCommitResult {
	    hash: string;
	    pushed: boolean;
	    pushError: string;

	    static createFrom(source: any = {}) {
	        return new GitCommitResult(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hash = source["hash"];
	        this.pushed = source["pushed"];
	        this.pushError = source["pushError"];
	    }
	}
	export class GitCommitState {
	    merging: boolean;
	    conflicts: string[];

	    static createFrom(source: any = {}) {
	        return new GitCommitState(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.merging = source["merging"];
	        this.conflicts = source["conflicts"];
	    }
	}
	export class GitFetchResult {
	    remote: string;
	    error: string;

	    static createFrom(source: any = {}) {
	        return new GitFetchResult(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.remote = source["remote"];
	        this.error = source["error"];
	    }
	}
	export class GitHistoryPage {
	    path: string;
	    repository: boolean;
	    branch: string;
	    commits: GitCommit[];
	    hasMore: boolean;
	    skip: number;
	    unpushed: number;

	    static createFrom(source: any = {}) {
	        return new GitHistoryPage(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.repository = source["repository"];
	        this.branch = source["branch"];
	        this.commits = this.convertValues(source["commits"], GitCommit);
	        this.hasMore = source["hasMore"];
	        this.skip = source["skip"];
	        this.unpushed = source["unpushed"];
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
	export class GitHubComment {
	    kind: string;
	    author: string;
	    body: string;
	    createdAt: string;
	    state: string;

	    static createFrom(source: any = {}) {
	        return new GitHubComment(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.author = source["author"];
	        this.body = source["body"];
	        this.createdAt = source["createdAt"];
	        this.state = source["state"];
	    }
	}
	export class GitHubCounts {
	    pullRequests: number;
	    pullRequestsMine: number;
	    issues: number;
	    issuesMine: number;
	    reviewRequests: number;

	    static createFrom(source: any = {}) {
	        return new GitHubCounts(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.pullRequests = source["pullRequests"];
	        this.pullRequestsMine = source["pullRequestsMine"];
	        this.issues = source["issues"];
	        this.issuesMine = source["issuesMine"];
	        this.reviewRequests = source["reviewRequests"];
	    }
	}
	export class GitHubLabel {
	    name: string;
	    color: string;

	    static createFrom(source: any = {}) {
	        return new GitHubLabel(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.color = source["color"];
	    }
	}
	export class GitHubDetail {
	    number: number;
	    title: string;
	    author: string;
	    labels: GitHubLabel[];
	    state: string;
	    isDraft: boolean;
	    comments: number;
	    createdAt: string;
	    updatedAt: string;
	    url: string;
	    reviewDecision: string;
	    headRef: string;
	    baseRef: string;
	    body: string;
	    discussion: GitHubComment[];
	    changedFiles: number;
	    additions: number;
	    deletions: number;
	    mergedAt: string;
	    checks: string;

	    static createFrom(source: any = {}) {
	        return new GitHubDetail(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.number = source["number"];
	        this.title = source["title"];
	        this.author = source["author"];
	        this.labels = this.convertValues(source["labels"], GitHubLabel);
	        this.state = source["state"];
	        this.isDraft = source["isDraft"];
	        this.comments = source["comments"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	        this.url = source["url"];
	        this.reviewDecision = source["reviewDecision"];
	        this.headRef = source["headRef"];
	        this.baseRef = source["baseRef"];
	        this.body = source["body"];
	        this.discussion = this.convertValues(source["discussion"], GitHubComment);
	        this.changedFiles = source["changedFiles"];
	        this.additions = source["additions"];
	        this.deletions = source["deletions"];
	        this.mergedAt = source["mergedAt"];
	        this.checks = source["checks"];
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
	export class GitHubFile {
	    path: string;
	    previousPath: string;
	    status: string;
	    additions: number;
	    deletions: number;
	    patch: string;

	    static createFrom(source: any = {}) {
	        return new GitHubFile(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.previousPath = source["previousPath"];
	        this.status = source["status"];
	        this.additions = source["additions"];
	        this.deletions = source["deletions"];
	        this.patch = source["patch"];
	    }
	}
	export class GitHubItem {
	    number: number;
	    title: string;
	    author: string;
	    labels: GitHubLabel[];
	    state: string;
	    isDraft: boolean;
	    comments: number;
	    createdAt: string;
	    updatedAt: string;
	    url: string;
	    reviewDecision: string;
	    headRef: string;
	    baseRef: string;

	    static createFrom(source: any = {}) {
	        return new GitHubItem(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.number = source["number"];
	        this.title = source["title"];
	        this.author = source["author"];
	        this.labels = this.convertValues(source["labels"], GitHubLabel);
	        this.state = source["state"];
	        this.isDraft = source["isDraft"];
	        this.comments = source["comments"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	        this.url = source["url"];
	        this.reviewDecision = source["reviewDecision"];
	        this.headRef = source["headRef"];
	        this.baseRef = source["baseRef"];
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

	export class GitHubNotice {
	    id: string;
	    repo: string;
	    kind: string;
	    number: number;
	    title: string;
	    url: string;
	    more: number;
	    moreAtLeast: boolean;
	    at: string;
	    read: boolean;

	    static createFrom(source: any = {}) {
	        return new GitHubNotice(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.repo = source["repo"];
	        this.kind = source["kind"];
	        this.number = source["number"];
	        this.title = source["title"];
	        this.url = source["url"];
	        this.more = source["more"];
	        this.moreAtLeast = source["moreAtLeast"];
	        this.at = source["at"];
	        this.read = source["read"];
	    }
	}
	export class GitHubPublishTargets {
	    available: boolean;
	    reason: string;
	    owners: string[];

	    static createFrom(source: any = {}) {
	        return new GitHubPublishTargets(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.available = source["available"];
	        this.reason = source["reason"];
	        this.owners = source["owners"];
	    }
	}
	export class GitHubRepoChoice {
	    repo: string;
	    dir: string;
	    current: boolean;

	    static createFrom(source: any = {}) {
	        return new GitHubRepoChoice(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.repo = source["repo"];
	        this.dir = source["dir"];
	        this.current = source["current"];
	    }
	}
	export class GitHubRepoInfo {
	    repo: string;
	    error: string;

	    static createFrom(source: any = {}) {
	        return new GitHubRepoInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.repo = source["repo"];
	        this.error = source["error"];
	    }
	}
	export class GitHubWatchStatus {
	    available: boolean;
	    reason: string;

	    static createFrom(source: any = {}) {
	        return new GitHubWatchStatus(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.available = source["available"];
	        this.reason = source["reason"];
	    }
	}
	export class GitMergeResult {
	    merged: boolean;
	    fastForward: boolean;
	    conflicts: string[];

	    static createFrom(source: any = {}) {
	        return new GitMergeResult(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.merged = source["merged"];
	        this.fastForward = source["fastForward"];
	        this.conflicts = source["conflicts"];
	    }
	}
	export class GitOpResult {
	    branch: string;
	    stashed: boolean;

	    static createFrom(source: any = {}) {
	        return new GitOpResult(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.branch = source["branch"];
	        this.stashed = source["stashed"];
	    }
	}
	export class GitRemoteBranch {
	    remote: string;
	    name: string;
	    hash: string;
	    committed: string;

	    static createFrom(source: any = {}) {
	        return new GitRemoteBranch(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.remote = source["remote"];
	        this.name = source["name"];
	        this.hash = source["hash"];
	        this.committed = source["committed"];
	    }
	}
	export class GitRemoteBranchList {
	    repository: boolean;
	    branches: GitRemoteBranch[];
	    fetchedAt: string;
	    truncated: boolean;

	    static createFrom(source: any = {}) {
	        return new GitRemoteBranchList(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.repository = source["repository"];
	        this.branches = this.convertValues(source["branches"], GitRemoteBranch);
	        this.fetchedAt = source["fetchedAt"];
	        this.truncated = source["truncated"];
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
	export class GitStash {
	    ref: string;
	    hash: string;
	    message: string;
	    branch: string;
	    created: string;

	    static createFrom(source: any = {}) {
	        return new GitStash(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ref = source["ref"];
	        this.hash = source["hash"];
	        this.message = source["message"];
	        this.branch = source["branch"];
	        this.created = source["created"];
	    }
	}
	export class GitSyncCommit {
	    hash: string;
	    shortHash: string;
	    subject: string;

	    static createFrom(source: any = {}) {
	        return new GitSyncCommit(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hash = source["hash"];
	        this.shortHash = source["shortHash"];
	        this.subject = source["subject"];
	    }
	}
	export class GitSyncPreview {
	    direction: string;
	    branch: string;
	    head: string;
	    target: string;
	    setUpstream: boolean;
	    remotes: string[];
	    remote: string;
	    diverged: boolean;
	    commits: GitSyncCommit[];
	    total: number;
	    truncated: boolean;

	    static createFrom(source: any = {}) {
	        return new GitSyncPreview(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.direction = source["direction"];
	        this.branch = source["branch"];
	        this.head = source["head"];
	        this.target = source["target"];
	        this.setUpstream = source["setUpstream"];
	        this.remotes = source["remotes"];
	        this.remote = source["remote"];
	        this.diverged = source["diverged"];
	        this.commits = this.convertValues(source["commits"], GitSyncCommit);
	        this.total = source["total"];
	        this.truncated = source["truncated"];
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
	export class GitSyncResult {
	    ok: boolean;
	    outcome: string;
	    message: string;

	    static createFrom(source: any = {}) {
	        return new GitSyncResult(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ok = source["ok"];
	        this.outcome = source["outcome"];
	        this.message = source["message"];
	    }
	}
	export class GroupInfo {
	    id: string;
	    name: string;
	    collapsed: boolean;
	    color: string;
	    bgColor: string;
	    fullRowColor: boolean;

	    static createFrom(source: any = {}) {
	        return new GroupInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.collapsed = source["collapsed"];
	        this.color = source["color"];
	        this.bgColor = source["bgColor"];
	        this.fullRowColor = source["fullRowColor"];
	    }
	}
	export class HistoryEntryInfo {
	    id: string;
	    agent: string;
	    content: string;
	    sessionId: string;
	    score: number;
	    kind?: string;
	    sessionName?: string;
	    noteScope?: string;
	    tabId?: string;
	    tabName?: string;
	    windowIdx: number;
	    pageId?: string;
	    pageTitle?: string;
	    pageIndex?: number;
	    pageCount?: number;

	    static createFrom(source: any = {}) {
	        return new HistoryEntryInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.agent = source["agent"];
	        this.content = source["content"];
	        this.sessionId = source["sessionId"];
	        this.score = source["score"];
	        this.kind = source["kind"];
	        this.sessionName = source["sessionName"];
	        this.noteScope = source["noteScope"];
	        this.tabId = source["tabId"];
	        this.tabName = source["tabName"];
	        this.windowIdx = source["windowIdx"];
	        this.pageId = source["pageId"];
	        this.pageTitle = source["pageTitle"];
	        this.pageIndex = source["pageIndex"];
	        this.pageCount = source["pageCount"];
	    }
	}
	export class ImportedScheme {
	    name: string;
	    source: string;
	    colors: Record<string, string>;

	    static createFrom(source: any = {}) {
	        return new ImportedScheme(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.source = source["source"];
	        this.colors = source["colors"];
	    }
	}
	export class InputDevice {
	    name: string;
	    description: string;
	    isDefault: boolean;

	    static createFrom(source: any = {}) {
	        return new InputDevice(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.description = source["description"];
	        this.isDefault = source["isDefault"];
	    }
	}
	export class InterruptedSession {
	    id: string;
	    name: string;
	    path: string;
	    agent: string;
	    color: string;
	    serverId: string;
	    agents: string[];
	    reopenTabs: number;
	    totalTabs: number;

	    static createFrom(source: any = {}) {
	        return new InterruptedSession(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.path = source["path"];
	        this.agent = source["agent"];
	        this.color = source["color"];
	        this.serverId = source["serverId"];
	        this.agents = source["agents"];
	        this.reopenTabs = source["reopenTabs"];
	        this.totalTabs = source["totalTabs"];
	    }
	}
	export class InterruptedWork {
	    projectId: string;
	    mode: string;
	    sessions: InterruptedSession[];

	    static createFrom(source: any = {}) {
	        return new InterruptedWork(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.projectId = source["projectId"];
	        this.mode = source["mode"];
	        this.sessions = this.convertValues(source["sessions"], InterruptedSession);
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
	export class LinkedFolder {
	    path: string;
	    isGitRepo: boolean;
	    missing: boolean;

	    static createFrom(source: any = {}) {
	        return new LinkedFolder(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.isGitRepo = source["isGitRepo"];
	        this.missing = source["missing"];
	    }
	}
	export class LockStatusInfo {
	    locked: boolean;
	    otherInstancePid: number;

	    static createFrom(source: any = {}) {
	        return new LockStatusInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.locked = source["locked"];
	        this.otherInstancePid = source["otherInstancePid"];
	    }
	}
	export class MCPSubtaskInfo {
	    id: string;
	    title: string;
	    description?: string;
	    status: string;
	    details?: string;
	    createdAt?: string;
	    dependencies?: string[];
	    parentId?: string;
	    testStrategy?: string;
	    rawJson?: string;

	    static createFrom(source: any = {}) {
	        return new MCPSubtaskInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.description = source["description"];
	        this.status = source["status"];
	        this.details = source["details"];
	        this.createdAt = source["createdAt"];
	        this.dependencies = source["dependencies"];
	        this.parentId = source["parentId"];
	        this.testStrategy = source["testStrategy"];
	        this.rawJson = source["rawJson"];
	    }
	}
	export class MCPTaskInfo {
	    id: string;
	    title: string;
	    description: string;
	    status: string;
	    priority: string;
	    tags: string[];
	    subtasks: MCPSubtaskInfo[];
	    dependencies: string[];
	    complexity?: number;
	    details?: string;
	    createdAt?: string;
	    updatedAt?: string;
	    completedAt?: string;
	    dueAt?: string;
	    sessionId?: string;
	    tabId?: string;
	    testStrategy?: string;
	    rawJson?: string;

	    static createFrom(source: any = {}) {
	        return new MCPTaskInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.description = source["description"];
	        this.status = source["status"];
	        this.priority = source["priority"];
	        this.tags = source["tags"];
	        this.subtasks = this.convertValues(source["subtasks"], MCPSubtaskInfo);
	        this.dependencies = source["dependencies"];
	        this.complexity = source["complexity"];
	        this.details = source["details"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	        this.completedAt = source["completedAt"];
	        this.dueAt = source["dueAt"];
	        this.sessionId = source["sessionId"];
	        this.tabId = source["tabId"];
	        this.testStrategy = source["testStrategy"];
	        this.rawJson = source["rawJson"];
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
	export class MobilePairing {
	    code: string;
	    url: string;
	    localUrl: string;
	    qrPng: string;
	    // Go type: time
	    expiresAt: any;

	    static createFrom(source: any = {}) {
	        return new MobilePairing(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.code = source["code"];
	        this.url = source["url"];
	        this.localUrl = source["localUrl"];
	        this.qrPng = source["qrPng"];
	        this.expiresAt = this.convertValues(source["expiresAt"], null);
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
	export class MobileSetup {
	    step: string;
	    installed: boolean;
	    loggedIn: boolean;
	    serving: boolean;
	    tailnetName: string;
	    platform: string;
	    commands: Record<string, string>;

	    static createFrom(source: any = {}) {
	        return new MobileSetup(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.step = source["step"];
	        this.installed = source["installed"];
	        this.loggedIn = source["loggedIn"];
	        this.serving = source["serving"];
	        this.tailnetName = source["tailnetName"];
	        this.platform = source["platform"];
	        this.commands = source["commands"];
	    }
	}
	export class MobileStatus {
	    running: boolean;
	    port: number;
	    error: string;

	    static createFrom(source: any = {}) {
	        return new MobileStatus(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.running = source["running"];
	        this.port = source["port"];
	        this.error = source["error"];
	    }
	}
	export class MultiplexerStatus {
	    available: boolean;
	    name: string;
	    version?: string;
	    hint?: string;
	    canInstall?: boolean;

	    static createFrom(source: any = {}) {
	        return new MultiplexerStatus(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.available = source["available"];
	        this.name = source["name"];
	        this.version = source["version"];
	        this.hint = source["hint"];
	        this.canInstall = source["canInstall"];
	    }
	}
	export class NewFolderPlan {
	    path: string;
	    error: string;

	    static createFrom(source: any = {}) {
	        return new NewFolderPlan(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.error = source["error"];
	    }
	}
	export class OnlineSchemeInfo {
	    name: string;
	    file: string;

	    static createFrom(source: any = {}) {
	        return new OnlineSchemeInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.file = source["file"];
	    }
	}
	export class PasswordList {
	    entries: passwords.Entry[];
	    sources: passwords.SourceStatus[];
	    pinned: passwords.PinnedPassword[];
	    usage: passwords.PasswordUse[];
	    sortMode: string;
	    sourceOrder: string[];
	    bitwardenInstalled: boolean;
	    keyringAvailable: boolean;

	    static createFrom(source: any = {}) {
	        return new PasswordList(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.entries = this.convertValues(source["entries"], passwords.Entry);
	        this.sources = this.convertValues(source["sources"], passwords.SourceStatus);
	        this.pinned = this.convertValues(source["pinned"], passwords.PinnedPassword);
	        this.usage = this.convertValues(source["usage"], passwords.PasswordUse);
	        this.sortMode = source["sortMode"];
	        this.sourceOrder = source["sourceOrder"];
	        this.bitwardenInstalled = source["bitwardenInstalled"];
	        this.keyringAvailable = source["keyringAvailable"];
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
	export class PatternRefreshResult {
	    version: number;
	    updated: boolean;

	    static createFrom(source: any = {}) {
	        return new PatternRefreshResult(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.updated = source["updated"];
	    }
	}
	export class PlannedWorktree {
	    dir: string;
	    branch: string;

	    static createFrom(source: any = {}) {
	        return new PlannedWorktree(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.dir = source["dir"];
	        this.branch = source["branch"];
	    }
	}
	export class PortableSessionInfo {
	    name: string;
	    path: string;
	    agent: string;
	    groupName: string;
	    tabs: number;
	    pathExists: boolean;

	    static createFrom(source: any = {}) {
	        return new PortableSessionInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.agent = source["agent"];
	        this.groupName = source["groupName"];
	        this.tabs = source["tabs"];
	        this.pathExists = source["pathExists"];
	    }
	}
	export class PortableFileInfo {
	    path: string;
	    token: string;
	    exportedAt: string;
	    appVersion: string;
	    sessions: PortableSessionInfo[];

	    static createFrom(source: any = {}) {
	        return new PortableFileInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.token = source["token"];
	        this.exportedAt = source["exportedAt"];
	        this.appVersion = source["appVersion"];
	        this.sessions = this.convertValues(source["sessions"], PortableSessionInfo);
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

	export class PreviewData {
	    content: string;
	    activity: string;

	    static createFrom(source: any = {}) {
	        return new PreviewData(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.content = source["content"];
	        this.activity = source["activity"];
	    }
	}
	export class ProjectActivityStatistics {
	    days: number;
	    recordingFrom: string;
	    updatedAt: string;
	    summary: ActivityStatsSummary;
	    series: ActivityStatsDay[];
	    agents: ActivityStatsAgent[];
	    sessions: ActivityStatsSession[];

	    static createFrom(source: any = {}) {
	        return new ProjectActivityStatistics(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.days = source["days"];
	        this.recordingFrom = source["recordingFrom"];
	        this.updatedAt = source["updatedAt"];
	        this.summary = this.convertValues(source["summary"], ActivityStatsSummary);
	        this.series = this.convertValues(source["series"], ActivityStatsDay);
	        this.agents = this.convertValues(source["agents"], ActivityStatsAgent);
	        this.sessions = this.convertValues(source["sessions"], ActivityStatsSession);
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
	export class ProjectGitSummary {
	    sessionId: string;
	    path: string;
	    repository: boolean;
	    repositoryRoot: string;
	    branch: string;
	    upstream: string;
	    dirty: boolean;
	    modifiedFiles: number;
	    ahead: number;
	    behind: number;
	    lastCommitHash: string;
	    lastCommitMessage: string;
	    lastCommitAuthor: string;
	    lastCommitAt: string;
	    error?: string;

	    static createFrom(source: any = {}) {
	        return new ProjectGitSummary(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionId = source["sessionId"];
	        this.path = source["path"];
	        this.repository = source["repository"];
	        this.repositoryRoot = source["repositoryRoot"];
	        this.branch = source["branch"];
	        this.upstream = source["upstream"];
	        this.dirty = source["dirty"];
	        this.modifiedFiles = source["modifiedFiles"];
	        this.ahead = source["ahead"];
	        this.behind = source["behind"];
	        this.lastCommitHash = source["lastCommitHash"];
	        this.lastCommitMessage = source["lastCommitMessage"];
	        this.lastCommitAuthor = source["lastCommitAuthor"];
	        this.lastCommitAt = source["lastCommitAt"];
	        this.error = source["error"];
	    }
	}
	export class ProjectInfo {
	    id: string;
	    name: string;
	    isLocked: boolean;

	    static createFrom(source: any = {}) {
	        return new ProjectInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.isLocked = source["isLocked"];
	    }
	}
	export class QuitPlan {
	    running: number;
	    mode: string;

	    static createFrom(source: any = {}) {
	        return new QuitPlan(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.running = source["running"];
	        this.mode = source["mode"];
	    }
	}
	export class RemoteDirEntryInfo {
	    name: string;
	    isDir: boolean;
	    size: number;

	    static createFrom(source: any = {}) {
	        return new RemoteDirEntryInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.isDir = source["isDir"];
	        this.size = source["size"];
	    }
	}
	export class RemoteDirListing {
	    path: string;
	    parent: string;
	    entries: RemoteDirEntryInfo[];

	    static createFrom(source: any = {}) {
	        return new RemoteDirListing(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.parent = source["parent"];
	        this.entries = this.convertValues(source["entries"], RemoteDirEntryInfo);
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
	export class RemoteSessionInfo {
	    name: string;
	    windows: number;
	    attached: boolean;
	    created: number;
	    owner?: string;
	    project?: string;
	    path?: string;
	    agent?: string;
	    ours: boolean;
	    thisMachine: boolean;
	    view: boolean;
	    viewSession?: string;
	    viewOf?: string;

	    static createFrom(source: any = {}) {
	        return new RemoteSessionInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.windows = source["windows"];
	        this.attached = source["attached"];
	        this.created = source["created"];
	        this.owner = source["owner"];
	        this.project = source["project"];
	        this.path = source["path"];
	        this.agent = source["agent"];
	        this.ours = source["ours"];
	        this.thisMachine = source["thisMachine"];
	        this.view = source["view"];
	        this.viewSession = source["viewSession"];
	        this.viewOf = source["viewOf"];
	    }
	}
	export class ReopenResult {
	    id: string;
	    ok: boolean;
	    error?: string;

	    static createFrom(source: any = {}) {
	        return new ReopenResult(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.ok = source["ok"];
	        this.error = source["error"];
	    }
	}
	export class RepositorySetup {
	    newFolder: boolean;
	    base: string;
	    name: string;
	    path: string;
	    init: boolean;
	    publish: boolean;
	    owner: string;
	    repoName: string;
	    visibility: string;

	    static createFrom(source: any = {}) {
	        return new RepositorySetup(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.newFolder = source["newFolder"];
	        this.base = source["base"];
	        this.name = source["name"];
	        this.path = source["path"];
	        this.init = source["init"];
	        this.publish = source["publish"];
	        this.owner = source["owner"];
	        this.repoName = source["repoName"];
	        this.visibility = source["visibility"];
	    }
	}
	export class RepositoryStep {
	    step: string;
	    done: boolean;
	    error: string;

	    static createFrom(source: any = {}) {
	        return new RepositoryStep(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.step = source["step"];
	        this.done = source["done"];
	        this.error = source["error"];
	    }
	}
	export class RepositorySetupResult {
	    path: string;
	    steps: RepositoryStep[];
	    remoteUrl: string;

	    static createFrom(source: any = {}) {
	        return new RepositorySetupResult(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.steps = this.convertValues(source["steps"], RepositoryStep);
	        this.remoteUrl = source["remoteUrl"];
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

	export class RunnerSuggestionInfo {
	    tool: string;
	    name: string;
	    command: string;
	    runIn: string;
	    added: boolean;

	    static createFrom(source: any = {}) {
	        return new RunnerSuggestionInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tool = source["tool"];
	        this.name = source["name"];
	        this.command = source["command"];
	        this.runIn = source["runIn"];
	        this.added = source["added"];
	    }
	}
	export class RunningTabCommand {
	    sessionId: string;
	    sessionName: string;
	    windowIdx: number;
	    tabName: string;
	    command: string;

	    static createFrom(source: any = {}) {
	        return new RunningTabCommand(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionId = source["sessionId"];
	        this.sessionName = source["sessionName"];
	        this.windowIdx = source["windowIdx"];
	        this.tabName = source["tabName"];
	        this.command = source["command"];
	    }
	}
	export class SSHConfigHostInfo {
	    alias: string;
	    hostName: string;
	    user: string;
	    port: number;
	    keyPath: string;
	    alreadyAdded: boolean;

	    static createFrom(source: any = {}) {
	        return new SSHConfigHostInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.alias = source["alias"];
	        this.hostName = source["hostName"];
	        this.user = source["user"];
	        this.port = source["port"];
	        this.keyPath = source["keyPath"];
	        this.alreadyAdded = source["alreadyAdded"];
	    }
	}
	export class SaveFileEditResult {
	    saved: boolean;
	    conflict?: string;
	    file?: session.EditableFile;

	    static createFrom(source: any = {}) {
	        return new SaveFileEditResult(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.saved = source["saved"];
	        this.conflict = source["conflict"];
	        this.file = this.convertValues(source["file"], session.EditableFile);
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

	export class ServerInfo {
	    id: string;
	    name: string;
	    host: string;
	    port: number;
	    user: string;
	    authMethod: string;
	    keyPath: string;
	    jumpHostId: string;
	    extraPath: string;
	    isDefault: boolean;
	    order: number;
	    hasPassword: boolean;
	    displayName: string;

	    static createFrom(source: any = {}) {
	        return new ServerInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.user = source["user"];
	        this.authMethod = source["authMethod"];
	        this.keyPath = source["keyPath"];
	        this.jumpHostId = source["jumpHostId"];
	        this.extraPath = source["extraPath"];
	        this.isDefault = source["isDefault"];
	        this.order = source["order"];
	        this.hasPassword = source["hasPassword"];
	        this.displayName = source["displayName"];
	    }
	}
	export class ServerSaveRequest {
	    id: string;
	    name: string;
	    host: string;
	    port: number;
	    user: string;
	    authMethod: string;
	    keyPath: string;
	    jumpHostId: string;
	    extraPath: string;
	    isDefault: boolean;
	    password: string;

	    static createFrom(source: any = {}) {
	        return new ServerSaveRequest(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.host = source["host"];
	        this.port = source["port"];
	        this.user = source["user"];
	        this.authMethod = source["authMethod"];
	        this.keyPath = source["keyPath"];
	        this.jumpHostId = source["jumpHostId"];
	        this.extraPath = source["extraPath"];
	        this.isDefault = source["isDefault"];
	        this.password = source["password"];
	    }
	}
	export class SessionInfo {
	    id: string;
	    name: string;
	    path: string;
	    diffDir: string;
	    status: string;
	    agent: string;
	    color: string;
	    bgColor: string;
	    fullRowColor: boolean;
	    groupId: string;
	    autoYes: boolean;
	    hideStatusLine: boolean;
	    githubCounts: string;
	    notes: string;
	    mainTabNotes: string;
	    favorite: boolean;
	    resumeSessionId: string;
	    serverId?: string;
	    serverName?: string;
	    tabServerNames?: Record<number, string>;
	    followedWindows: session.FollowedWindow[];
	    mainWindowStopped: boolean;
	    updatedAt?: string;
	    tabOrder: number[];
	    extraArgs: string;
	    tabTextColor: string;
	    tabBackgroundColor: string;
	    terminalTheme: string;
	    terminalFontSize: number;
	    hideViewBar: number;
	    hideStatusBar: number;
	    viewOrder: string[];
	    mainWindowIndex: number;
	    lastWindowIndex: number;
	    isGitRepo: boolean;

	    static createFrom(source: any = {}) {
	        return new SessionInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.path = source["path"];
	        this.diffDir = source["diffDir"];
	        this.status = source["status"];
	        this.agent = source["agent"];
	        this.color = source["color"];
	        this.bgColor = source["bgColor"];
	        this.fullRowColor = source["fullRowColor"];
	        this.groupId = source["groupId"];
	        this.autoYes = source["autoYes"];
	        this.hideStatusLine = source["hideStatusLine"];
	        this.githubCounts = source["githubCounts"];
	        this.notes = source["notes"];
	        this.mainTabNotes = source["mainTabNotes"];
	        this.favorite = source["favorite"];
	        this.resumeSessionId = source["resumeSessionId"];
	        this.serverId = source["serverId"];
	        this.serverName = source["serverName"];
	        this.tabServerNames = source["tabServerNames"];
	        this.followedWindows = this.convertValues(source["followedWindows"], session.FollowedWindow);
	        this.mainWindowStopped = source["mainWindowStopped"];
	        this.updatedAt = source["updatedAt"];
	        this.tabOrder = source["tabOrder"];
	        this.extraArgs = source["extraArgs"];
	        this.tabTextColor = source["tabTextColor"];
	        this.tabBackgroundColor = source["tabBackgroundColor"];
	        this.terminalTheme = source["terminalTheme"];
	        this.terminalFontSize = source["terminalFontSize"];
	        this.hideViewBar = source["hideViewBar"];
	        this.hideStatusBar = source["hideStatusBar"];
	        this.viewOrder = source["viewOrder"];
	        this.mainWindowIndex = source["mainWindowIndex"];
	        this.lastWindowIndex = source["lastWindowIndex"];
	        this.isGitRepo = source["isGitRepo"];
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
	export class TemplateTabInfo {
	    name: string;
	    agent: string;
	    customCommand: string;
	    autoYes: boolean;
	    extraArgs: string;
	    workDir: string;

	    static createFrom(source: any = {}) {
	        return new TemplateTabInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.agent = source["agent"];
	        this.customCommand = source["customCommand"];
	        this.autoYes = source["autoYes"];
	        this.extraArgs = source["extraArgs"];
	        this.workDir = source["workDir"];
	    }
	}
	export class SessionTemplateInfo {
	    id: string;
	    name: string;
	    description: string;
	    sessionName: string;
	    path: string;
	    agent: string;
	    autoYes: boolean;
	    extraArgs: string;
	    needsPath: boolean;
	    tabs: TemplateTabInfo[];
	    useCount: number;

	    static createFrom(source: any = {}) {
	        return new SessionTemplateInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.description = source["description"];
	        this.sessionName = source["sessionName"];
	        this.path = source["path"];
	        this.agent = source["agent"];
	        this.autoYes = source["autoYes"];
	        this.extraArgs = source["extraArgs"];
	        this.needsPath = source["needsPath"];
	        this.tabs = this.convertValues(source["tabs"], TemplateTabInfo);
	        this.useCount = source["useCount"];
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
	export class SettingsInfo {
	    compactList: boolean;
	    hideStatusLines: boolean;
	    showAgentIcons: boolean;
	    showClaudeFiveHourRing: boolean;
	    showClaudeSevenDayRing: boolean;
	    showCodexUsageRing: boolean;
	    showGeminiUsageRing: boolean;
	    sortByActivity: boolean;
	    sidebarHideInactive: boolean;
	    sidebarActiveWithinDays: number;
	    favoritesCollapsed: boolean;
	    dictationSendWithoutEnter: boolean;
	    codexUseDaemon: boolean;
	    hideYoloBadge: boolean;
	    showUpdateBadge: boolean;
	    hideTabUpdateBadge: boolean;
	    showResumeBadge: boolean;
	    hideRemoteBadge: boolean;
	    splitView: boolean;
	    markedSessionId: string;
	    lastSessionId: string;
	    markedWindowIdx: number;
	    language: string;
	    uiTheme: string;
	    uiAccent: string;
	    uiBackground: string;
	    uiBackgroundColor: string;
	    notesBackground: string;
	    notesBackgroundColor: string;
	    notesText: string;
	    notesTextColor: string;
	    terminalRenderer: string;
	    terminalCopyMode: string;
	    terminalCopyKeepLayout: boolean;
	    terminalCopyCleanAgents: string[];
	    quitStopsSessions: string;
	    statusModelDisplay: string;
	    statusHideEffort: boolean;
	    githubPlacement: string;
	    githubHideCounts: boolean;
	    githubSessionCounts: string;
	    githubPlainIssues: boolean;
	    githubIssueCount: string;
	    githubPrCount: string;
	    githubHideReviews: boolean;
	    githubRepoCounts: Record<string, session.GitHubRepoCounting>;
	    githubWatch: Record<string, session.GitHubWatch>;
	    terminalFontFamily: string;
	    terminalShell: string;
	    shellChoices: session.ShellChoice[];
	    gitBranchDisplay: string;
	    notesDefaultScope: string;
	    tasksDefaultFilter: string;
	    diffFlatFileList: boolean;
	    trashRetentionDays: number;
	    checkpointAutoPruneDays: number;
	    taskMasterEnabled: boolean;
	    restoreLastSession: boolean;
	    restartReopen: string;
	    terminalFontSize: number;
	    agentFontSize: number;
	    hideViewBar: boolean;
	    agentHideViewBar: boolean;
	    hideStatusBar: boolean;
	    agentHideStatusBar: boolean;
	    notifyOnWaiting: boolean;
	    notifyDesktop: boolean;
	    notifyNtfy: boolean;
	    ntfyUrl: string;
	    externalEditor: string;
	    terminalTheme: string;
	    agentDefaultTheme: string;
	    shortcutOverrides: Record<string, any>;
	    diffAboveHeight: number;
	    dictationBuffer?: session.PanelGeometry;
	    diffSideBySide: boolean;
	    diffHunksOnly: boolean;
	    diffLastFile: Record<string, string>;
	    newFolderBase: string;
	    agentTerminalThemes: Record<string, string>;
	    customTerminalThemes: session.CustomTerminalTheme[];
	    viewOrder: string[];
	    viewOrderDrag: string;

	    static createFrom(source: any = {}) {
	        return new SettingsInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.compactList = source["compactList"];
	        this.hideStatusLines = source["hideStatusLines"];
	        this.showAgentIcons = source["showAgentIcons"];
	        this.showClaudeFiveHourRing = source["showClaudeFiveHourRing"];
	        this.showClaudeSevenDayRing = source["showClaudeSevenDayRing"];
	        this.showCodexUsageRing = source["showCodexUsageRing"];
	        this.showGeminiUsageRing = source["showGeminiUsageRing"];
	        this.sortByActivity = source["sortByActivity"];
	        this.sidebarHideInactive = source["sidebarHideInactive"];
	        this.sidebarActiveWithinDays = source["sidebarActiveWithinDays"];
	        this.favoritesCollapsed = source["favoritesCollapsed"];
	        this.dictationSendWithoutEnter = source["dictationSendWithoutEnter"];
	        this.codexUseDaemon = source["codexUseDaemon"];
	        this.hideYoloBadge = source["hideYoloBadge"];
	        this.showUpdateBadge = source["showUpdateBadge"];
	        this.hideTabUpdateBadge = source["hideTabUpdateBadge"];
	        this.showResumeBadge = source["showResumeBadge"];
	        this.hideRemoteBadge = source["hideRemoteBadge"];
	        this.splitView = source["splitView"];
	        this.markedSessionId = source["markedSessionId"];
	        this.lastSessionId = source["lastSessionId"];
	        this.markedWindowIdx = source["markedWindowIdx"];
	        this.language = source["language"];
	        this.uiTheme = source["uiTheme"];
	        this.uiAccent = source["uiAccent"];
	        this.uiBackground = source["uiBackground"];
	        this.uiBackgroundColor = source["uiBackgroundColor"];
	        this.notesBackground = source["notesBackground"];
	        this.notesBackgroundColor = source["notesBackgroundColor"];
	        this.notesText = source["notesText"];
	        this.notesTextColor = source["notesTextColor"];
	        this.terminalRenderer = source["terminalRenderer"];
	        this.terminalCopyMode = source["terminalCopyMode"];
	        this.terminalCopyKeepLayout = source["terminalCopyKeepLayout"];
	        this.terminalCopyCleanAgents = source["terminalCopyCleanAgents"];
	        this.quitStopsSessions = source["quitStopsSessions"];
	        this.statusModelDisplay = source["statusModelDisplay"];
	        this.statusHideEffort = source["statusHideEffort"];
	        this.githubPlacement = source["githubPlacement"];
	        this.githubHideCounts = source["githubHideCounts"];
	        this.githubSessionCounts = source["githubSessionCounts"];
	        this.githubPlainIssues = source["githubPlainIssues"];
	        this.githubIssueCount = source["githubIssueCount"];
	        this.githubPrCount = source["githubPrCount"];
	        this.githubHideReviews = source["githubHideReviews"];
	        this.githubRepoCounts = this.convertValues(source["githubRepoCounts"], session.GitHubRepoCounting, true);
	        this.githubWatch = this.convertValues(source["githubWatch"], session.GitHubWatch, true);
	        this.terminalFontFamily = source["terminalFontFamily"];
	        this.terminalShell = source["terminalShell"];
	        this.shellChoices = this.convertValues(source["shellChoices"], session.ShellChoice);
	        this.gitBranchDisplay = source["gitBranchDisplay"];
	        this.notesDefaultScope = source["notesDefaultScope"];
	        this.tasksDefaultFilter = source["tasksDefaultFilter"];
	        this.diffFlatFileList = source["diffFlatFileList"];
	        this.trashRetentionDays = source["trashRetentionDays"];
	        this.checkpointAutoPruneDays = source["checkpointAutoPruneDays"];
	        this.taskMasterEnabled = source["taskMasterEnabled"];
	        this.restoreLastSession = source["restoreLastSession"];
	        this.restartReopen = source["restartReopen"];
	        this.terminalFontSize = source["terminalFontSize"];
	        this.agentFontSize = source["agentFontSize"];
	        this.hideViewBar = source["hideViewBar"];
	        this.agentHideViewBar = source["agentHideViewBar"];
	        this.hideStatusBar = source["hideStatusBar"];
	        this.agentHideStatusBar = source["agentHideStatusBar"];
	        this.notifyOnWaiting = source["notifyOnWaiting"];
	        this.notifyDesktop = source["notifyDesktop"];
	        this.notifyNtfy = source["notifyNtfy"];
	        this.ntfyUrl = source["ntfyUrl"];
	        this.externalEditor = source["externalEditor"];
	        this.terminalTheme = source["terminalTheme"];
	        this.agentDefaultTheme = source["agentDefaultTheme"];
	        this.shortcutOverrides = source["shortcutOverrides"];
	        this.diffAboveHeight = source["diffAboveHeight"];
	        this.dictationBuffer = this.convertValues(source["dictationBuffer"], session.PanelGeometry);
	        this.diffSideBySide = source["diffSideBySide"];
	        this.diffHunksOnly = source["diffHunksOnly"];
	        this.diffLastFile = source["diffLastFile"];
	        this.newFolderBase = source["newFolderBase"];
	        this.agentTerminalThemes = source["agentTerminalThemes"];
	        this.customTerminalThemes = this.convertValues(source["customTerminalThemes"], session.CustomTerminalTheme);
	        this.viewOrder = source["viewOrder"];
	        this.viewOrderDrag = source["viewOrderDrag"];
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
	export class SidebarUpdate {
	    projectId: string;
	    activities: Record<string, string>;
	    statusLines: Record<string, string>;
	    spinnerTexts: Record<string, string>;
	    tabStatuses: Record<string, Array<TabStatusInfo>>;
	    tabAvailability: Record<string, Array<TabAvailability>>;
	    lastActive: Record<string, string>;
	    conversationsChanged?: boolean;

	    static createFrom(source: any = {}) {
	        return new SidebarUpdate(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.projectId = source["projectId"];
	        this.activities = source["activities"];
	        this.statusLines = source["statusLines"];
	        this.spinnerTexts = source["spinnerTexts"];
	        this.tabStatuses = this.convertValues(source["tabStatuses"], Array<TabStatusInfo>, true);
	        this.tabAvailability = this.convertValues(source["tabAvailability"], Array<TabAvailability>, true);
	        this.lastActive = source["lastActive"];
	        this.conversationsChanged = source["conversationsChanged"];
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
	export class SubtaskInfo {
	    id: string;
	    title: string;
	    description?: string;
	    details?: string;
	    status: string;
	    done: boolean;
	    createdAt: string;

	    static createFrom(source: any = {}) {
	        return new SubtaskInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.description = source["description"];
	        this.details = source["details"];
	        this.status = source["status"];
	        this.done = source["done"];
	        this.createdAt = source["createdAt"];
	    }
	}
	export class TabAvailability {
	    windowIdx: number;
	    unreachable?: boolean;
	    missing?: boolean;

	    static createFrom(source: any = {}) {
	        return new TabAvailability(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.windowIdx = source["windowIdx"];
	        this.unreachable = source["unreachable"];
	        this.missing = source["missing"];
	    }
	}
	export class TabModel {
	    model: string;
	    switched: boolean;
	    at: string;
	    conversation: string;
	    effort: string;

	    static createFrom(source: any = {}) {
	        return new TabModel(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.model = source["model"];
	        this.switched = source["switched"];
	        this.at = source["at"];
	        this.conversation = source["conversation"];
	        this.effort = source["effort"];
	    }
	}
	export class TabMoveResult {
	    sessionId: string;
	    sessionName: string;
	    windowIdx: number;
	    tabsMoved: number;
	    tasksMoved: number;

	    static createFrom(source: any = {}) {
	        return new TabMoveResult(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionId = source["sessionId"];
	        this.sessionName = source["sessionName"];
	        this.windowIdx = source["windowIdx"];
	        this.tabsMoved = source["tabsMoved"];
	        this.tasksMoved = source["tasksMoved"];
	    }
	}
	export class TabStatusInfo {
	    windowIdx: number;
	    agent: string;
	    name: string;
	    activity: string;
	    statusLine: string;
	    spinnerText: string;
	    yolo: boolean;
	    yoloNotInEffect?: boolean;
	    unreachable?: boolean;
	    missing?: boolean;
	    hideStatusLine: boolean;
	    runCommand?: string;
	    runState?: string;
	    update?: session.UpdateNotice;

	    static createFrom(source: any = {}) {
	        return new TabStatusInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.windowIdx = source["windowIdx"];
	        this.agent = source["agent"];
	        this.name = source["name"];
	        this.activity = source["activity"];
	        this.statusLine = source["statusLine"];
	        this.spinnerText = source["spinnerText"];
	        this.yolo = source["yolo"];
	        this.yoloNotInEffect = source["yoloNotInEffect"];
	        this.unreachable = source["unreachable"];
	        this.missing = source["missing"];
	        this.hideStatusLine = source["hideStatusLine"];
	        this.runCommand = source["runCommand"];
	        this.runState = source["runState"];
	        this.update = this.convertValues(source["update"], session.UpdateNotice);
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
	export class TaskInfo {
	    id: string;
	    title: string;
	    description: string;
	    details?: string;
	    status: string;
	    priority: string;
	    tags: string[];
	    subtasks: SubtaskInfo[];
	    dependencies: string[];
	    createdAt: string;
	    updatedAt: string;
	    completedAt?: string;
	    dueAt?: string;
	    sessionId?: string;
	    tabId?: string;

	    static createFrom(source: any = {}) {
	        return new TaskInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.description = source["description"];
	        this.details = source["details"];
	        this.status = source["status"];
	        this.priority = source["priority"];
	        this.tags = source["tags"];
	        this.subtasks = this.convertValues(source["subtasks"], SubtaskInfo);
	        this.dependencies = source["dependencies"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	        this.completedAt = source["completedAt"];
	        this.dueAt = source["dueAt"];
	        this.sessionId = source["sessionId"];
	        this.tabId = source["tabId"];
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
	export class TaskOverviewItem {
	    id: string;
	    title: string;
	    description: string;
	    details?: string;
	    status: string;
	    priority: string;
	    tags: string[];
	    subtasks: SubtaskInfo[];
	    dependencies: string[];
	    createdAt: string;
	    updatedAt: string;
	    completedAt?: string;
	    dueAt?: string;
	    sessionId?: string;
	    tabId?: string;
	    projectId: string;
	    projectName: string;
	    projectPath: string;
	    projectTask?: boolean;
	    sessionName?: string;
	    sessionColor?: string;
	    overdue: boolean;

	    static createFrom(source: any = {}) {
	        return new TaskOverviewItem(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.description = source["description"];
	        this.details = source["details"];
	        this.status = source["status"];
	        this.priority = source["priority"];
	        this.tags = source["tags"];
	        this.subtasks = this.convertValues(source["subtasks"], SubtaskInfo);
	        this.dependencies = source["dependencies"];
	        this.createdAt = source["createdAt"];
	        this.updatedAt = source["updatedAt"];
	        this.completedAt = source["completedAt"];
	        this.dueAt = source["dueAt"];
	        this.sessionId = source["sessionId"];
	        this.tabId = source["tabId"];
	        this.projectId = source["projectId"];
	        this.projectName = source["projectName"];
	        this.projectPath = source["projectPath"];
	        this.projectTask = source["projectTask"];
	        this.sessionName = source["sessionName"];
	        this.sessionColor = source["sessionColor"];
	        this.overdue = source["overdue"];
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

	export class TerminalServer {


	    static createFrom(source: any = {}) {
	        return new TerminalServer(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);

	    }
	}
	export class TokenUsageItem {
	    machine: string;
	    machineName: string;
	    conversation: string;
	    agent: string;
	    cwd: string;
	    lastUnix: number;
	    model: string;
	    subagent: boolean;
	    input: number;
	    output: number;
	    cacheRead: number;
	    cacheWrite: number;
	    responses: number;
	    name: string;
	    title: string;
	    background: boolean;
	    continues: string;
	    projectId: string;
	    projectName: string;
	    sessionId: string;
	    sessionName: string;
	    tabName: string;

	    static createFrom(source: any = {}) {
	        return new TokenUsageItem(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.machine = source["machine"];
	        this.machineName = source["machineName"];
	        this.conversation = source["conversation"];
	        this.agent = source["agent"];
	        this.cwd = source["cwd"];
	        this.lastUnix = source["lastUnix"];
	        this.model = source["model"];
	        this.subagent = source["subagent"];
	        this.input = source["input"];
	        this.output = source["output"];
	        this.cacheRead = source["cacheRead"];
	        this.cacheWrite = source["cacheWrite"];
	        this.responses = source["responses"];
	        this.name = source["name"];
	        this.title = source["title"];
	        this.background = source["background"];
	        this.continues = source["continues"];
	        this.projectId = source["projectId"];
	        this.projectName = source["projectName"];
	        this.sessionId = source["sessionId"];
	        this.sessionName = source["sessionName"];
	        this.tabName = source["tabName"];
	    }
	}
	export class TokenUsageMachine {
	    id: string;
	    name: string;
	    local: boolean;
	    lastScanUnix: number;
	    error: string;
	    enabled: boolean;

	    static createFrom(source: any = {}) {
	        return new TokenUsageMachine(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.local = source["local"];
	        this.lastScanUnix = source["lastScanUnix"];
	        this.error = source["error"];
	        this.enabled = source["enabled"];
	    }
	}
	export class TokenUsageReport {
	    items: TokenUsageItem[];
	    machines: TokenUsageMachine[];
	    scanning: boolean;

	    static createFrom(source: any = {}) {
	        return new TokenUsageReport(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.items = this.convertValues(source["items"], TokenUsageItem);
	        this.machines = this.convertValues(source["machines"], TokenUsageMachine);
	        this.scanning = source["scanning"];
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
	export class TrashItemInfo {
	    id: string;
	    kind: string;
	    name: string;
	    parentSessionId: string;
	    parentSessionName: string;
	    deletedAt: string;

	    static createFrom(source: any = {}) {
	        return new TrashItemInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.kind = source["kind"];
	        this.name = source["name"];
	        this.parentSessionId = source["parentSessionId"];
	        this.parentSessionName = source["parentSessionName"];
	        this.deletedAt = source["deletedAt"];
	    }
	}
	export class UpdateInfo {
	    available: boolean;
	    currentVersion: string;
	    latestVersion: string;
	    canAutoInstall: boolean;
	    manualInstallHint: string;
	    manualInstallURL: string;

	    static createFrom(source: any = {}) {
	        return new UpdateInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.available = source["available"];
	        this.currentVersion = source["currentVersion"];
	        this.latestVersion = source["latestVersion"];
	        this.canAutoInstall = source["canAutoInstall"];
	        this.manualInstallHint = source["manualInstallHint"];
	        this.manualInstallURL = source["manualInstallURL"];
	    }
	}
	export class UsageRings {
	    claude?: ClaudeUsageInfo;
	    codex?: CodexUsageInfo;
	    gemini?: GeminiUsageInfo;
	    showFiveHour: boolean;
	    showSevenDay: boolean;

	    static createFrom(source: any = {}) {
	        return new UsageRings(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.claude = this.convertValues(source["claude"], ClaudeUsageInfo);
	        this.codex = this.convertValues(source["codex"], CodexUsageInfo);
	        this.gemini = this.convertValues(source["gemini"], GeminiUsageInfo);
	        this.showFiveHour = source["showFiveHour"];
	        this.showSevenDay = source["showSevenDay"];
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
	export class Worktree {
	    path: string;
	    branch: string;
	    detached: boolean;
	    current: boolean;

	    static createFrom(source: any = {}) {
	        return new Worktree(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.branch = source["branch"];
	        this.detached = source["detached"];
	        this.current = source["current"];
	    }
	}
	export class WorktreeInfo {
	    dir: string;
	    branch: string;
	    changedFiles: number;
	    unmergedCommits: number;
	    hasWork: boolean;

	    static createFrom(source: any = {}) {
	        return new WorktreeInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.dir = source["dir"];
	        this.branch = source["branch"];
	        this.changedFiles = source["changedFiles"];
	        this.unmergedCommits = source["unmergedCommits"];
	        this.hasWork = source["hasWork"];
	    }
	}

}

export namespace mobile {

	export class Device {
	    id: string;
	    name: string;
	    // Go type: time
	    createdAt: any;
	    // Go type: time
	    lastSeen: any;

	    static createFrom(source: any = {}) {
	        return new Device(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.createdAt = this.convertValues(source["createdAt"], null);
	        this.lastSeen = this.convertValues(source["lastSeen"], null);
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

export namespace passwords {

	export class Entry {
	    source: string;
	    id: string;
	    name: string;
	    username: string;
	    group: string;

	    static createFrom(source: any = {}) {
	        return new Entry(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.source = source["source"];
	        this.id = source["id"];
	        this.name = source["name"];
	        this.username = source["username"];
	        this.group = source["group"];
	    }
	}
	export class PasswordUse {
	    source: string;
	    id: string;
	    last: string;
	    count: number;

	    static createFrom(source: any = {}) {
	        return new PasswordUse(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.source = source["source"];
	        this.id = source["id"];
	        this.last = source["last"];
	        this.count = source["count"];
	    }
	}
	export class PinnedPassword {
	    source: string;
	    id: string;
	    name: string;

	    static createFrom(source: any = {}) {
	        return new PinnedPassword(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.source = source["source"];
	        this.id = source["id"];
	        this.name = source["name"];
	    }
	}
	export class SourceStatus {
	    source: string;
	    available: boolean;
	    enabled: boolean;
	    locked: boolean;
	    detail: string;
	    keyFile: string;
	    error: string;
	    name: string;
	    tool: string;
	    listCommand: string;
	    getCommand: string;

	    static createFrom(source: any = {}) {
	        return new SourceStatus(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.source = source["source"];
	        this.available = source["available"];
	        this.enabled = source["enabled"];
	        this.locked = source["locked"];
	        this.detail = source["detail"];
	        this.keyFile = source["keyFile"];
	        this.error = source["error"];
	        this.name = source["name"];
	        this.tool = source["tool"];
	        this.listCommand = source["listCommand"];
	        this.getCommand = source["getCommand"];
	    }
	}

}

export namespace remote {

	export class CheckStep {
	    name: string;
	    status: string;
	    detail?: string;

	    static createFrom(source: any = {}) {
	        return new CheckStep(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.status = source["status"];
	        this.detail = source["detail"];
	    }
	}
	export class MultiplexerPlan {
	    command: string;
	    packageManager: string;
	    needsSudo: boolean;
	    possible: boolean;
	    reason?: string;
	    wouldRemove?: string[];
	    preview?: string;

	    static createFrom(source: any = {}) {
	        return new MultiplexerPlan(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.command = source["command"];
	        this.packageManager = source["packageManager"];
	        this.needsSudo = source["needsSudo"];
	        this.possible = source["possible"];
	        this.reason = source["reason"];
	        this.wouldRemove = source["wouldRemove"];
	        this.preview = source["preview"];
	    }
	}

}

export namespace session {

	export class BrowseEntry {
	    name: string;
	    path: string;
	    isDir: boolean;
	    size: number;
	    modTime: string;
	    unreadable: boolean;

	    static createFrom(source: any = {}) {
	        return new BrowseEntry(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.isDir = source["isDir"];
	        this.size = source["size"];
	        this.modTime = source["modTime"];
	        this.unreadable = source["unreadable"];
	    }
	}
	export class BrowseFile {
	    path: string;
	    absPath: string;
	    content: string;
	    size: number;
	    binary: boolean;
	    truncated: boolean;

	    static createFrom(source: any = {}) {
	        return new BrowseFile(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.absPath = source["absPath"];
	        this.content = source["content"];
	        this.size = source["size"];
	        this.binary = source["binary"];
	        this.truncated = source["truncated"];
	    }
	}
	export class BrowseListing {
	    path: string;
	    absPath: string;
	    entries: BrowseEntry[];
	    truncated: boolean;
	    totalEntries: number;

	    static createFrom(source: any = {}) {
	        return new BrowseListing(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.absPath = source["absPath"];
	        this.entries = this.convertValues(source["entries"], BrowseEntry);
	        this.truncated = source["truncated"];
	        this.totalEntries = source["totalEntries"];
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
	export class ContentMatch {
	    path: string;
	    line: number;
	    text: string;
	    col: number;
	    length: number;

	    static createFrom(source: any = {}) {
	        return new ContentMatch(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.line = source["line"];
	        this.text = source["text"];
	        this.col = source["col"];
	        this.length = source["length"];
	    }
	}
	export class ContentSearchResult {
	    matches: ContentMatch[];
	    truncated: boolean;
	    filesSearched: number;
	    filesSkipped: number;

	    static createFrom(source: any = {}) {
	        return new ContentSearchResult(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.matches = this.convertValues(source["matches"], ContentMatch);
	        this.truncated = source["truncated"];
	        this.filesSearched = source["filesSearched"];
	        this.filesSkipped = source["filesSkipped"];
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
	export class CustomTerminalTheme {
	    id: string;
	    name: string;
	    colors: Record<string, string>;

	    static createFrom(source: any = {}) {
	        return new CustomTerminalTheme(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.colors = source["colors"];
	    }
	}
	export class DiffHunk {
	    header: string;
	    body: string;
	    index: number;
	    added: number;
	    removed: number;
	    patch: string;

	    static createFrom(source: any = {}) {
	        return new DiffHunk(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.header = source["header"];
	        this.body = source["body"];
	        this.index = source["index"];
	        this.added = source["added"];
	        this.removed = source["removed"];
	        this.patch = source["patch"];
	    }
	}
	export class DiffFile {
	    path: string;
	    oldPath: string;
	    status: string;
	    header: string;
	    hunks: DiffHunk[];
	    added: number;
	    removed: number;
	    binary: boolean;

	    static createFrom(source: any = {}) {
	        return new DiffFile(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.oldPath = source["oldPath"];
	        this.status = source["status"];
	        this.header = source["header"];
	        this.hunks = this.convertValues(source["hunks"], DiffHunk);
	        this.added = source["added"];
	        this.removed = source["removed"];
	        this.binary = source["binary"];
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
	export class DiffFileSummary {
	    path: string;
	    oldPath: string;
	    status: string;
	    added: number;
	    removed: number;
	    binary: boolean;

	    static createFrom(source: any = {}) {
	        return new DiffFileSummary(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.oldPath = source["oldPath"];
	        this.status = source["status"];
	        this.added = source["added"];
	        this.removed = source["removed"];
	        this.binary = source["binary"];
	    }
	}

	export class FileShape {
	    bom: boolean;
	    lineEnding: string;
	    mixed: boolean;
	    trailingNewline: boolean;
	    empty: boolean;

	    static createFrom(source: any = {}) {
	        return new FileShape(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.bom = source["bom"];
	        this.lineEnding = source["lineEnding"];
	        this.mixed = source["mixed"];
	        this.trailingNewline = source["trailingNewline"];
	        this.empty = source["empty"];
	    }
	}
	export class EditableFile {
	    path: string;
	    absPath: string;
	    root: string;
	    text: string;
	    shape: FileShape;
	    version: string;
	    mode: number;
	    size: number;
	    editable: boolean;
	    notEditableReason?: string;

	    static createFrom(source: any = {}) {
	        return new EditableFile(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.absPath = source["absPath"];
	        this.root = source["root"];
	        this.text = source["text"];
	        this.shape = this.convertValues(source["shape"], FileShape);
	        this.version = source["version"];
	        this.mode = source["mode"];
	        this.size = source["size"];
	        this.editable = source["editable"];
	        this.notEditableReason = source["notEditableReason"];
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
	export class IndexedFile {
	    path: string;
	    name: string;
	    size: number;

	    static createFrom(source: any = {}) {
	        return new IndexedFile(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.size = source["size"];
	    }
	}
	export class FileIndex {
	    files: IndexedFile[];
	    truncated: boolean;
	    skippedDirs: string[];
	    includedAll: boolean;

	    static createFrom(source: any = {}) {
	        return new FileIndex(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.files = this.convertValues(source["files"], IndexedFile);
	        this.truncated = source["truncated"];
	        this.skippedDirs = source["skippedDirs"];
	        this.includedAll = source["includedAll"];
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

	export class NotePage {
	    id: string;
	    title: string;
	    text: string;

	    static createFrom(source: any = {}) {
	        return new NotePage(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.title = source["title"];
	        this.text = source["text"];
	    }
	}
	export class FollowedWindow {
	    id?: string;
	    index: number;
	    agent: string;
	    name: string;
	    custom_command: string;
	    auto_yes: boolean;
	    resume_session_id: string;
	    notes?: string;
	    note_pages?: NotePage[];
	    extra_args?: string;
	    stopped?: boolean;
	    terminal_theme?: string;
	    terminal_font_size?: number;
	    hide_view_bar?: number;
	    hide_status_bar?: number;
	    view_order?: string[];
	    text_color?: string;
	    background_color?: string;
	    work_dir?: string;
	    diff_dir?: string;
	    linked_dirs?: string[];
	    hide_status_line?: boolean;
	    run_command?: string;
	    close_on_exit?: string;
	    return_to_window?: number;
	    worktree_dir?: string;
	    worktree_branch?: string;
	    worktree_repo_root?: string;
	    server_id?: string;

	    static createFrom(source: any = {}) {
	        return new FollowedWindow(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.index = source["index"];
	        this.agent = source["agent"];
	        this.name = source["name"];
	        this.custom_command = source["custom_command"];
	        this.auto_yes = source["auto_yes"];
	        this.resume_session_id = source["resume_session_id"];
	        this.notes = source["notes"];
	        this.note_pages = this.convertValues(source["note_pages"], NotePage);
	        this.extra_args = source["extra_args"];
	        this.stopped = source["stopped"];
	        this.terminal_theme = source["terminal_theme"];
	        this.terminal_font_size = source["terminal_font_size"];
	        this.hide_view_bar = source["hide_view_bar"];
	        this.hide_status_bar = source["hide_status_bar"];
	        this.view_order = source["view_order"];
	        this.text_color = source["text_color"];
	        this.background_color = source["background_color"];
	        this.work_dir = source["work_dir"];
	        this.diff_dir = source["diff_dir"];
	        this.linked_dirs = source["linked_dirs"];
	        this.hide_status_line = source["hide_status_line"];
	        this.run_command = source["run_command"];
	        this.close_on_exit = source["close_on_exit"];
	        this.return_to_window = source["return_to_window"];
	        this.worktree_dir = source["worktree_dir"];
	        this.worktree_branch = source["worktree_branch"];
	        this.worktree_repo_root = source["worktree_repo_root"];
	        this.server_id = source["server_id"];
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
	export class GitHubRepoCounting {
	    issues?: string;
	    prs?: string;

	    static createFrom(source: any = {}) {
	        return new GitHubRepoCounting(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.issues = source["issues"];
	        this.prs = source["prs"];
	    }
	}
	export class GitHubWatch {
	    issues?: string;
	    prs?: string;
	    reviews?: boolean;
	    own?: boolean;

	    static createFrom(source: any = {}) {
	        return new GitHubWatch(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.issues = source["issues"];
	        this.prs = source["prs"];
	        this.reviews = source["reviews"];
	        this.own = source["own"];
	    }
	}


	export class PaneScroll {
	    inMode: boolean;
	    scrolled: boolean;

	    static createFrom(source: any = {}) {
	        return new PaneScroll(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.inMode = source["inMode"];
	        this.scrolled = source["scrolled"];
	    }
	}
	export class PanelGeometry {
	    x: number;
	    y: number;
	    w: number;
	    h: number;

	    static createFrom(source: any = {}) {
	        return new PanelGeometry(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.x = source["x"];
	        this.y = source["y"];
	        this.w = source["w"];
	        this.h = source["h"];
	    }
	}
	export class Placeholder {
	    name: string;
	    default?: string;

	    static createFrom(source: any = {}) {
	        return new Placeholder(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.default = source["default"];
	    }
	}
	export class QuickJumpEntry {
	    sessionId: string;
	    windowIdx: number;
	    label?: string;

	    static createFrom(source: any = {}) {
	        return new QuickJumpEntry(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionId = source["sessionId"];
	        this.windowIdx = source["windowIdx"];
	        this.label = source["label"];
	    }
	}
	export class RestoreResult {
	    sessionId: string;
	    windowIdx: number;

	    static createFrom(source: any = {}) {
	        return new RestoreResult(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.sessionId = source["sessionId"];
	        this.windowIdx = source["windowIdx"];
	    }
	}
	export class ShellChoice {
	    command: string;
	    label: string;

	    static createFrom(source: any = {}) {
	        return new ShellChoice(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.command = source["command"];
	        this.label = source["label"];
	    }
	}
	export class UpdateNotice {
	    kind: string;
	    blocking: boolean;
	    current?: string;
	    version?: string;
	    command?: string;

	    static createFrom(source: any = {}) {
	        return new UpdateNotice(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.blocking = source["blocking"];
	        this.current = source["current"];
	        this.version = source["version"];
	        this.command = source["command"];
	    }
	}
	export class WindowInfo {
	    Index: number;
	    Name: string;
	    Active: boolean;
	    Followed: boolean;
	    Agent: string;
	    Dead: boolean;
	    ExitStatus: number;
	    TextColor: string;
	    BackgroundColor: string;

	    static createFrom(source: any = {}) {
	        return new WindowInfo(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Index = source["Index"];
	        this.Name = source["Name"];
	        this.Active = source["Active"];
	        this.Followed = source["Followed"];
	        this.Agent = source["Agent"];
	        this.Dead = source["Dead"];
	        this.ExitStatus = source["ExitStatus"];
	        this.TextColor = source["TextColor"];
	        this.BackgroundColor = source["BackgroundColor"];
	    }
	}

}

export namespace whatsnew {

	export class Section {
	    kind: string;
	    title: string;
	    intro: string[];
	    items: string[];

	    static createFrom(source: any = {}) {
	        return new Section(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.title = source["title"];
	        this.intro = source["intro"];
	        this.items = source["items"];
	    }
	}
	export class Entry {
	    version: string;
	    date: string;
	    intro: string[];
	    sections: Section[];

	    static createFrom(source: any = {}) {
	        return new Entry(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.date = source["date"];
	        this.intro = source["intro"];
	        this.sections = this.convertValues(source["sections"], Section);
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
	export class Launch {
	    show: boolean;
	    since: string;
	    versions: string[];
	    current: string;

	    static createFrom(source: any = {}) {
	        return new Launch(source);
	    }

	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.show = source["show"];
	        this.since = source["since"];
	        this.versions = source["versions"];
	        this.current = source["current"];
	    }
	}

}
