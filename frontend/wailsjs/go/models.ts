export namespace app {
	
	export class APIKeyInfo {
	    id: number;
	    name: string;
	    key_prefix: string;
	    role: string;
	    scoped_tag_id?: number;
	    scoped_tag_name: string;
	    is_revoked: boolean;
	    created_at: string;
	    last_used_at?: string;
	    revoked_at?: string;
	
	    static createFrom(source: any = {}) {
	        return new APIKeyInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.key_prefix = source["key_prefix"];
	        this.role = source["role"];
	        this.scoped_tag_id = source["scoped_tag_id"];
	        this.scoped_tag_name = source["scoped_tag_name"];
	        this.is_revoked = source["is_revoked"];
	        this.created_at = source["created_at"];
	        this.last_used_at = source["last_used_at"];
	        this.revoked_at = source["revoked_at"];
	    }
	}
	export class APIKeyCreateResult {
	    key: string;
	    info: APIKeyInfo;
	
	    static createFrom(source: any = {}) {
	        return new APIKeyCreateResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.info = this.convertValues(source["info"], APIKeyInfo);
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
	
	export class APIStatus {
	    running: boolean;
	    port: number;
	    bind_all: boolean;
	    url: string;
	    request_count: number;
	    version: string;
	
	    static createFrom(source: any = {}) {
	        return new APIStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.running = source["running"];
	        this.port = source["port"];
	        this.bind_all = source["bind_all"];
	        this.url = source["url"];
	        this.request_count = source["request_count"];
	        this.version = source["version"];
	    }
	}
	export class BackupInspection {
	    has_identity: boolean;
	    target_has_identity: boolean;
	    target_publication_tags: string[];
	
	    static createFrom(source: any = {}) {
	        return new BackupInspection(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.has_identity = source["has_identity"];
	        this.target_has_identity = source["target_has_identity"];
	        this.target_publication_tags = source["target_publication_tags"];
	    }
	}
	export class BackupSummary {
	    clips: number;
	    tags: number;
	    plugins: number;
	    watch_folders: number;
	
	    static createFrom(source: any = {}) {
	        return new BackupSummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.clips = source["clips"];
	        this.tags = source["tags"];
	        this.plugins = source["plugins"];
	        this.watch_folders = source["watch_folders"];
	    }
	}
	export class BackupManifest {
	    format_version: number;
	    app_version: string;
	    // Go type: time
	    created_at: any;
	    platform: string;
	    summary: BackupSummary;
	    excluded: string[];
	
	    static createFrom(source: any = {}) {
	        return new BackupManifest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.format_version = source["format_version"];
	        this.app_version = source["app_version"];
	        this.created_at = this.convertValues(source["created_at"], null);
	        this.platform = source["platform"];
	        this.summary = this.convertValues(source["summary"], BackupSummary);
	        this.excluded = source["excluded"];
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
	
	export class CleanStaleResult {
	    count: number;
	    bytes: number;
	
	    static createFrom(source: any = {}) {
	        return new CleanStaleResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.count = source["count"];
	        this.bytes = source["bytes"];
	    }
	}
	export class ClipData {
	    id: number;
	    content_type: string;
	    data: string;
	    filename: string;
	    valid_utf8: boolean;
	    data_encoding: string;
	    size?: number;
	    too_large?: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ClipData(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.content_type = source["content_type"];
	        this.data = source["data"];
	        this.filename = source["filename"];
	        this.valid_utf8 = source["valid_utf8"];
	        this.data_encoding = source["data_encoding"];
	        this.size = source["size"];
	        this.too_large = source["too_large"];
	    }
	}
	export class ClipListRequest {
	    mode: string;
	    archived: boolean;
	    tag_ids: number[];
	    hidden_tag_ids: number[];
	    folder_tag_id: number;
	    query: string;
	    search_content: boolean;
	    sort_field: string;
	    sort_dir: string;
	    offset: number;
	    limit: number;
	    load_session?: string;
	    load_gen?: number;
	
	    static createFrom(source: any = {}) {
	        return new ClipListRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.mode = source["mode"];
	        this.archived = source["archived"];
	        this.tag_ids = source["tag_ids"];
	        this.hidden_tag_ids = source["hidden_tag_ids"];
	        this.folder_tag_id = source["folder_tag_id"];
	        this.query = source["query"];
	        this.search_content = source["search_content"];
	        this.sort_field = source["sort_field"];
	        this.sort_dir = source["sort_dir"];
	        this.offset = source["offset"];
	        this.limit = source["limit"];
	        this.load_session = source["load_session"];
	        this.load_gen = source["load_gen"];
	    }
	}
	export class ClipMatch {
	    id: number;
	    filename: string;
	    content_hash: string;
	
	    static createFrom(source: any = {}) {
	        return new ClipMatch(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.filename = source["filename"];
	        this.content_hash = source["content_hash"];
	    }
	}
	export class Tag {
	    id: number;
	    name: string;
	    color: string;
	    count: number;
	
	    static createFrom(source: any = {}) {
	        return new Tag(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.color = source["color"];
	        this.count = source["count"];
	    }
	}
	export class ClipPreview {
	    id: number;
	    content_type: string;
	    filename: string;
	    // Go type: time
	    created_at: any;
	    // Go type: time
	    expires_at?: any;
	    preview: string;
	    is_archived: boolean;
	    tags: Tag[];
	    size: number;
	    duplicate_count: number;
	    content_hash?: string;
	
	    static createFrom(source: any = {}) {
	        return new ClipPreview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.content_type = source["content_type"];
	        this.filename = source["filename"];
	        this.created_at = this.convertValues(source["created_at"], null);
	        this.expires_at = this.convertValues(source["expires_at"], null);
	        this.preview = source["preview"];
	        this.is_archived = source["is_archived"];
	        this.tags = this.convertValues(source["tags"], Tag);
	        this.size = source["size"];
	        this.duplicate_count = source["duplicate_count"];
	        this.content_hash = source["content_hash"];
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
	export class ClipPage {
	    clips: ClipPreview[];
	    total: number;
	    offset: number;
	    has_more: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ClipPage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.clips = this.convertValues(source["clips"], ClipPreview);
	        this.total = source["total"];
	        this.offset = source["offset"];
	        this.has_more = source["has_more"];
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
	
	export class CompactResult {
	    before: number;
	    after: number;
	
	    static createFrom(source: any = {}) {
	        return new CompactResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.before = source["before"];
	        this.after = source["after"];
	    }
	}
	export class DiffResult {
	    similarity: number;
	    diff_data_url: string;
	
	    static createFrom(source: any = {}) {
	        return new DiffResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.similarity = source["similarity"];
	        this.diff_data_url = source["diff_data_url"];
	    }
	}
	export class DragCapability {
	    enabled: boolean;
	    strategy: string;
	    reason: string;
	    native_drag: boolean;
	
	    static createFrom(source: any = {}) {
	        return new DragCapability(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.enabled = source["enabled"];
	        this.strategy = source["strategy"];
	        this.reason = source["reason"];
	        this.native_drag = source["native_drag"];
	    }
	}
	export class DuplicateGroup {
	    content_hash: string;
	    filename: string;
	    content_type: string;
	    count: number;
	    oldest_id: number;
	
	    static createFrom(source: any = {}) {
	        return new DuplicateGroup(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.content_hash = source["content_hash"];
	        this.filename = source["filename"];
	        this.content_type = source["content_type"];
	        this.count = source["count"];
	        this.oldest_id = source["oldest_id"];
	    }
	}
	export class FileData {
	    name: string;
	    content_type: string;
	    data: string;
	
	    static createFrom(source: any = {}) {
	        return new FileData(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.content_type = source["content_type"];
	        this.data = source["data"];
	    }
	}
	export class FollowInfo {
	    id: number;
	    remote_peer_id: string;
	    local_tag_id: number;
	    local_tag_name: string;
	    status: string;
	    paused: boolean;
	    clips_received: number;
	    last_seq: number;
	    last_seen_at?: number;
	    created_at: number;
	
	    static createFrom(source: any = {}) {
	        return new FollowInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.remote_peer_id = source["remote_peer_id"];
	        this.local_tag_id = source["local_tag_id"];
	        this.local_tag_name = source["local_tag_name"];
	        this.status = source["status"];
	        this.paused = source["paused"];
	        this.clips_received = source["clips_received"];
	        this.last_seq = source["last_seq"];
	        this.last_seen_at = source["last_seen_at"];
	        this.created_at = source["created_at"];
	    }
	}
	export class HiddenClipInfo {
	    count: number;
	    tags: string[];
	
	    static createFrom(source: any = {}) {
	        return new HiddenClipInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.count = source["count"];
	        this.tags = source["tags"];
	    }
	}
	export class ImportApplyResult {
	    rel_path: string;
	    action: string;
	    clip_id: number;
	    tag_id: number;
	    imported: boolean;
	    trashed: boolean;
	    status: string;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new ImportApplyResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rel_path = source["rel_path"];
	        this.action = source["action"];
	        this.clip_id = source["clip_id"];
	        this.tag_id = source["tag_id"];
	        this.imported = source["imported"];
	        this.trashed = source["trashed"];
	        this.status = source["status"];
	        this.error = source["error"];
	    }
	}
	export class ImportApplySummary {
	    results: ImportApplyResult[];
	    imported: number;
	    trashed: number;
	    skipped: number;
	    failed: number;
	
	    static createFrom(source: any = {}) {
	        return new ImportApplySummary(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.results = this.convertValues(source["results"], ImportApplyResult);
	        this.imported = source["imported"];
	        this.trashed = source["trashed"];
	        this.skipped = source["skipped"];
	        this.failed = source["failed"];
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
	export class ImportDecision {
	    rel_path: string;
	    action: string;
	    tag_name: string;
	
	    static createFrom(source: any = {}) {
	        return new ImportDecision(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rel_path = source["rel_path"];
	        this.action = source["action"];
	        this.tag_name = source["tag_name"];
	    }
	}
	export class ImportDuplicate {
	    clip_id: number;
	    filename: string;
	    // Go type: time
	    created_at: any;
	    is_archived: boolean;
	    tags: Tag[];
	
	    static createFrom(source: any = {}) {
	        return new ImportDuplicate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.clip_id = source["clip_id"];
	        this.filename = source["filename"];
	        this.created_at = this.convertValues(source["created_at"], null);
	        this.is_archived = source["is_archived"];
	        this.tags = this.convertValues(source["tags"], Tag);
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
	export class ImportInspection {
	    rel_path: string;
	    name: string;
	    dir: string;
	    size: number;
	    // Go type: time
	    mod_time: any;
	    content_type: string;
	    content_hash: string;
	    preview_data: string;
	    preview_omitted: string;
	    exif?: imagemeta.EXIF;
	    duplicates: ImportDuplicate[];
	    suggested_tag: string;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new ImportInspection(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rel_path = source["rel_path"];
	        this.name = source["name"];
	        this.dir = source["dir"];
	        this.size = source["size"];
	        this.mod_time = this.convertValues(source["mod_time"], null);
	        this.content_type = source["content_type"];
	        this.content_hash = source["content_hash"];
	        this.preview_data = source["preview_data"];
	        this.preview_omitted = source["preview_omitted"];
	        this.exif = this.convertValues(source["exif"], imagemeta.EXIF);
	        this.duplicates = this.convertValues(source["duplicates"], ImportDuplicate);
	        this.suggested_tag = source["suggested_tag"];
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
	export class ImportScanEntry {
	    rel_path: string;
	    name: string;
	    dir: string;
	    size: number;
	    // Go type: time
	    mod_time: any;
	    content_type: string;
	
	    static createFrom(source: any = {}) {
	        return new ImportScanEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rel_path = source["rel_path"];
	        this.name = source["name"];
	        this.dir = source["dir"];
	        this.size = source["size"];
	        this.mod_time = this.convertValues(source["mod_time"], null);
	        this.content_type = source["content_type"];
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
	export class ImportScanSkipped {
	    dotted: number;
	    symlinks: number;
	    non_regular: number;
	    app_temp: number;
	    app_clips: number;
	    unreadable: number;
	
	    static createFrom(source: any = {}) {
	        return new ImportScanSkipped(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.dotted = source["dotted"];
	        this.symlinks = source["symlinks"];
	        this.non_regular = source["non_regular"];
	        this.app_temp = source["app_temp"];
	        this.app_clips = source["app_clips"];
	        this.unreadable = source["unreadable"];
	    }
	}
	export class ImportScanResult {
	    root: string;
	    recursive: boolean;
	    entries: ImportScanEntry[];
	    truncated: boolean;
	    skipped: ImportScanSkipped;
	    trash_recoverable: boolean;
	
	    static createFrom(source: any = {}) {
	        return new ImportScanResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.root = source["root"];
	        this.recursive = source["recursive"];
	        this.entries = this.convertValues(source["entries"], ImportScanEntry);
	        this.truncated = source["truncated"];
	        this.skipped = this.convertValues(source["skipped"], ImportScanSkipped);
	        this.trash_recoverable = source["trash_recoverable"];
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
	
	export class MarkdownCachedImageResult {
	    hit: boolean;
	    content_type?: string;
	    data?: string;
	    size?: number;
	    width?: number;
	    height?: number;
	    decoded_size?: number;
	
	    static createFrom(source: any = {}) {
	        return new MarkdownCachedImageResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.hit = source["hit"];
	        this.content_type = source["content_type"];
	        this.data = source["data"];
	        this.size = source["size"];
	        this.width = source["width"];
	        this.height = source["height"];
	        this.decoded_size = source["decoded_size"];
	    }
	}
	export class MarkdownImageCacheStats {
	    entries: number;
	    bytes: number;
	
	    static createFrom(source: any = {}) {
	        return new MarkdownImageCacheStats(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.entries = source["entries"];
	        this.bytes = source["bytes"];
	    }
	}
	export class MarkdownImageData {
	    clip_id: number;
	    content_type: string;
	    data: string;
	    size: number;
	    width: number;
	    height: number;
	    decoded_size: number;
	
	    static createFrom(source: any = {}) {
	        return new MarkdownImageData(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.clip_id = source["clip_id"];
	        this.content_type = source["content_type"];
	        this.data = source["data"];
	        this.size = source["size"];
	        this.width = source["width"];
	        this.height = source["height"];
	        this.decoded_size = source["decoded_size"];
	    }
	}
	export class MarkdownReferenceCandidate {
	    clip_id: number;
	    filename: string;
	    content_type: string;
	    is_archived: boolean;
	    matched_tag_paths: string[];
	
	    static createFrom(source: any = {}) {
	        return new MarkdownReferenceCandidate(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.clip_id = source["clip_id"];
	        this.filename = source["filename"];
	        this.content_type = source["content_type"];
	        this.is_archived = source["is_archived"];
	        this.matched_tag_paths = source["matched_tag_paths"];
	    }
	}
	export class MarkdownReferenceResult {
	    reference: string;
	    path: string;
	    fragment: string;
	    status: string;
	    error?: string;
	    candidates: MarkdownReferenceCandidate[];
	
	    static createFrom(source: any = {}) {
	        return new MarkdownReferenceResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.reference = source["reference"];
	        this.path = source["path"];
	        this.fragment = source["fragment"];
	        this.status = source["status"];
	        this.error = source["error"];
	        this.candidates = this.convertValues(source["candidates"], MarkdownReferenceCandidate);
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
	export class MarkdownRemoteImageResult {
	    request_id: string;
	    content_type: string;
	    data: string;
	    size: number;
	    width: number;
	    height: number;
	    decoded_size: number;
	    cached: boolean;
	
	    static createFrom(source: any = {}) {
	        return new MarkdownRemoteImageResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.request_id = source["request_id"];
	        this.content_type = source["content_type"];
	        this.data = source["data"];
	        this.size = source["size"];
	        this.width = source["width"];
	        this.height = source["height"];
	        this.decoded_size = source["decoded_size"];
	        this.cached = source["cached"];
	    }
	}
	export class MergeTagPreview {
	    clip_count: number;
	    descendant_count: number;
	    blockers: string[];
	    source_name: string;
	    dest_name: string;
	
	    static createFrom(source: any = {}) {
	        return new MergeTagPreview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.clip_count = source["clip_count"];
	        this.descendant_count = source["descendant_count"];
	        this.blockers = source["blockers"];
	        this.source_name = source["source_name"];
	        this.dest_name = source["dest_name"];
	    }
	}
	export class OrphanReport {
	    plugin_storage: number;
	    plugin_permissions: number;
	    stale_follows: number;
	    stale_auto_tags: number;
	    stale_hidden_tag_ids: number;
	
	    static createFrom(source: any = {}) {
	        return new OrphanReport(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.plugin_storage = source["plugin_storage"];
	        this.plugin_permissions = source["plugin_permissions"];
	        this.stale_follows = source["stale_follows"];
	        this.stale_auto_tags = source["stale_auto_tags"];
	        this.stale_hidden_tag_ids = source["stale_hidden_tag_ids"];
	    }
	}
	export class PathProbe {
	    input: string;
	    path: string;
	    exists: boolean;
	    is_dir: boolean;
	    is_regular: boolean;
	    is_temp: boolean;
	    name: string;
	    size: number;
	
	    static createFrom(source: any = {}) {
	        return new PathProbe(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.input = source["input"];
	        this.path = source["path"];
	        this.exists = source["exists"];
	        this.is_dir = source["is_dir"];
	        this.is_regular = source["is_regular"];
	        this.is_temp = source["is_temp"];
	        this.name = source["name"];
	        this.size = source["size"];
	    }
	}
	export class PrepareTransferRequest {
	    clip_id: number;
	    channel: string;
	
	    static createFrom(source: any = {}) {
	        return new PrepareTransferRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.clip_id = source["clip_id"];
	        this.channel = source["channel"];
	    }
	}
	export class PreparedTransferItem {
	    clip_id: number;
	    abs_path: string;
	    file_url: string;
	    transfer_url: string;
	    filename: string;
	    content_type: string;
	    // Go type: time
	    lease_expires_at: any;
	
	    static createFrom(source: any = {}) {
	        return new PreparedTransferItem(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.clip_id = source["clip_id"];
	        this.abs_path = source["abs_path"];
	        this.file_url = source["file_url"];
	        this.transfer_url = source["transfer_url"];
	        this.filename = source["filename"];
	        this.content_type = source["content_type"];
	        this.lease_expires_at = this.convertValues(source["lease_expires_at"], null);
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
	export class QuickPasteClip {
	    id: number;
	    name: string;
	    type: string;
	    size: number;
	    preview: string;
	    slot: number;
	    mode: string;
	
	    static createFrom(source: any = {}) {
	        return new QuickPasteClip(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.type = source["type"];
	        this.size = source["size"];
	        this.preview = source["preview"];
	        this.slot = source["slot"];
	        this.mode = source["mode"];
	    }
	}
	export class ReleaseInfo {
	    version: string;
	    url: string;
	
	    static createFrom(source: any = {}) {
	        return new ReleaseInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.url = source["url"];
	    }
	}
	export class ServeInfo {
	    tag_id: number;
	    tag_name: string;
	    port: number;
	    bind_all: boolean;
	    url: string;
	    running: boolean;
	    request_count: number;
	    api_access: string;
	
	    static createFrom(source: any = {}) {
	        return new ServeInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tag_id = source["tag_id"];
	        this.tag_name = source["tag_name"];
	        this.port = source["port"];
	        this.bind_all = source["bind_all"];
	        this.url = source["url"];
	        this.running = source["running"];
	        this.request_count = source["request_count"];
	        this.api_access = source["api_access"];
	    }
	}
	export class ShareInfo {
	    id: number;
	    tag_id: number;
	    tag_name: string;
	    share_string: string;
	    status: string;
	    followers: number;
	    clips_pushed: number;
	    last_seq: number;
	    created_at: number;
	
	    static createFrom(source: any = {}) {
	        return new ShareInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.tag_id = source["tag_id"];
	        this.tag_name = source["tag_name"];
	        this.share_string = source["share_string"];
	        this.status = source["status"];
	        this.followers = source["followers"];
	        this.clips_pushed = source["clips_pushed"];
	        this.last_seq = source["last_seq"];
	        this.created_at = source["created_at"];
	    }
	}
	export class ShareLinkInfo {
	    id: number;
	    clip_id: number;
	    token_prefix: string;
	    name: string;
	    is_revoked: boolean;
	    expires_at?: string;
	    max_downloads?: number;
	    download_count: number;
	    created_at: string;
	    last_used_at?: string;
	
	    static createFrom(source: any = {}) {
	        return new ShareLinkInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.clip_id = source["clip_id"];
	        this.token_prefix = source["token_prefix"];
	        this.name = source["name"];
	        this.is_revoked = source["is_revoked"];
	        this.expires_at = source["expires_at"];
	        this.max_downloads = source["max_downloads"];
	        this.download_count = source["download_count"];
	        this.created_at = source["created_at"];
	        this.last_used_at = source["last_used_at"];
	    }
	}
	export class ShareLinkCreateResult {
	    token: string;
	    path: string;
	    info: ShareLinkInfo;
	
	    static createFrom(source: any = {}) {
	        return new ShareLinkCreateResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.token = source["token"];
	        this.path = source["path"];
	        this.info = this.convertValues(source["info"], ShareLinkInfo);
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
	
	export class ShareLogEntry {
	    timestamp: number;
	    level: string;
	    scope: string;
	    follow_id?: number;
	    publication_id?: number;
	    sync_id?: number;
	    message: string;
	
	    static createFrom(source: any = {}) {
	        return new ShareLogEntry(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.timestamp = source["timestamp"];
	        this.level = source["level"];
	        this.scope = source["scope"];
	        this.follow_id = source["follow_id"];
	        this.publication_id = source["publication_id"];
	        this.sync_id = source["sync_id"];
	        this.message = source["message"];
	    }
	}
	export class StaleFile {
	    source: string;
	    name: string;
	    size: number;
	    age_hours: number;
	
	    static createFrom(source: any = {}) {
	        return new StaleFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.source = source["source"];
	        this.name = source["name"];
	        this.size = source["size"];
	        this.age_hours = source["age_hours"];
	    }
	}
	export class StartNativeDragRequest {
	    clip_id: number;
	    abs_path: string;
	
	    static createFrom(source: any = {}) {
	        return new StartNativeDragRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.clip_id = source["clip_id"];
	        this.abs_path = source["abs_path"];
	    }
	}
	export class SyncInfo {
	    id: number;
	    local_tag_id: number;
	    local_tag_name: string;
	    invite_string: string;
	    status: string;
	    paused: boolean;
	    online_peers: number;
	    known_peers: number;
	    clip_count: number;
	    last_synced_at?: number;
	    created_at: number;
	
	    static createFrom(source: any = {}) {
	        return new SyncInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.local_tag_id = source["local_tag_id"];
	        this.local_tag_name = source["local_tag_name"];
	        this.invite_string = source["invite_string"];
	        this.status = source["status"];
	        this.paused = source["paused"];
	        this.online_peers = source["online_peers"];
	        this.known_peers = source["known_peers"];
	        this.clip_count = source["clip_count"];
	        this.last_synced_at = source["last_synced_at"];
	        this.created_at = source["created_at"];
	    }
	}
	
	export class TransferCapabilities {
	    drag_out: DragCapability;
	    clipboard_file: boolean;
	    clipboard_rich_text: boolean;
	    open_with_apps: boolean;
	
	    static createFrom(source: any = {}) {
	        return new TransferCapabilities(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.drag_out = this.convertValues(source["drag_out"], DragCapability);
	        this.clipboard_file = source["clipboard_file"];
	        this.clipboard_rich_text = source["clipboard_rich_text"];
	        this.open_with_apps = source["open_with_apps"];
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
	export class WatchStatus {
	    global_paused: boolean;
	    active_count: number;
	    total_count: number;
	    unavailable_count: number;
	    is_watching: boolean;
	
	    static createFrom(source: any = {}) {
	        return new WatchStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.global_paused = source["global_paused"];
	        this.active_count = source["active_count"];
	        this.total_count = source["total_count"];
	        this.unavailable_count = source["unavailable_count"];
	        this.is_watching = source["is_watching"];
	    }
	}
	export class WatchedFolder {
	    id: number;
	    path: string;
	    filter_mode: string;
	    filter_presets: string[];
	    filter_regex: string;
	    process_existing: boolean;
	    auto_archive: boolean;
	    auto_tag_id?: number;
	    is_paused: boolean;
	    // Go type: time
	    created_at: any;
	    exists: boolean;
	    watch_error?: string;
	
	    static createFrom(source: any = {}) {
	        return new WatchedFolder(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.path = source["path"];
	        this.filter_mode = source["filter_mode"];
	        this.filter_presets = source["filter_presets"];
	        this.filter_regex = source["filter_regex"];
	        this.process_existing = source["process_existing"];
	        this.auto_archive = source["auto_archive"];
	        this.auto_tag_id = source["auto_tag_id"];
	        this.is_paused = source["is_paused"];
	        this.created_at = this.convertValues(source["created_at"], null);
	        this.exists = source["exists"];
	        this.watch_error = source["watch_error"];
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
	export class WatchedFolderConfig {
	    path: string;
	    filter_mode: string;
	    filter_presets: string[];
	    filter_regex: string;
	    process_existing: boolean;
	    auto_archive: boolean;
	    auto_tag_id?: number;
	
	    static createFrom(source: any = {}) {
	        return new WatchedFolderConfig(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.filter_mode = source["filter_mode"];
	        this.filter_presets = source["filter_presets"];
	        this.filter_regex = source["filter_regex"];
	        this.process_existing = source["process_existing"];
	        this.auto_archive = source["auto_archive"];
	        this.auto_tag_id = source["auto_tag_id"];
	    }
	}

}

export namespace autostart {
	
	export class Status {
	    supported: boolean;
	    enabled: boolean;
	    hidden: boolean;
	    target: string;
	    current: string;
	    target_missing: boolean;
	    other_copy: boolean;
	    disabled_by_system: boolean;
	    location: string;
	
	    static createFrom(source: any = {}) {
	        return new Status(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.supported = source["supported"];
	        this.enabled = source["enabled"];
	        this.hidden = source["hidden"];
	        this.target = source["target"];
	        this.current = source["current"];
	        this.target_missing = source["target_missing"];
	        this.other_copy = source["other_copy"];
	        this.disabled_by_system = source["disabled_by_system"];
	        this.location = source["location"];
	    }
	}

}

export namespace imagemeta {
	
	export class GPS {
	    latitude: number;
	    longitude: number;
	
	    static createFrom(source: any = {}) {
	        return new GPS(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.latitude = source["latitude"];
	        this.longitude = source["longitude"];
	    }
	}
	export class EXIF {
	    camera_make?: string;
	    camera_model?: string;
	    lens?: string;
	    iso?: number;
	    aperture?: number;
	    shutter_speed?: number;
	    focal_length?: number;
	    date?: string;
	    gps?: GPS;
	
	    static createFrom(source: any = {}) {
	        return new EXIF(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.camera_make = source["camera_make"];
	        this.camera_model = source["camera_model"];
	        this.lens = source["lens"];
	        this.iso = source["iso"];
	        this.aperture = source["aperture"];
	        this.shutter_speed = source["shutter_speed"];
	        this.focal_length = source["focal_length"];
	        this.date = source["date"];
	        this.gps = this.convertValues(source["gps"], GPS);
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

export namespace main {
	
	export class AppInfo {
	    version: string;
	    commit: string;
	    update_check_enabled: boolean;
	    update?: app.ReleaseInfo;
	
	    static createFrom(source: any = {}) {
	        return new AppInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.commit = source["commit"];
	        this.update_check_enabled = source["update_check_enabled"];
	        this.update = this.convertValues(source["update"], app.ReleaseInfo);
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
	export class ClipboardImage {
	    data: string;
	    content_type: string;
	
	    static createFrom(source: any = {}) {
	        return new ClipboardImage(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.data = source["data"];
	        this.content_type = source["content_type"];
	    }
	}
	export class DesktopLifecycle {
	    platform: string;
	    keep_running_when_closed: boolean;
	    keep_running_active: boolean;
	    launch_at_login: autostart.Status;
	    launch_at_login_error: string;
	
	    static createFrom(source: any = {}) {
	        return new DesktopLifecycle(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.platform = source["platform"];
	        this.keep_running_when_closed = source["keep_running_when_closed"];
	        this.keep_running_active = source["keep_running_active"];
	        this.launch_at_login = this.convertValues(source["launch_at_login"], autostart.Status);
	        this.launch_at_login_error = source["launch_at_login_error"];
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
	export class FileProviderStatus {
	    supported: boolean;
	    enabled: boolean;
	    running: boolean;
	    message: string;
	    recoveryPath: string;
	    location: string;
	    path: string;
	
	    static createFrom(source: any = {}) {
	        return new FileProviderStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.supported = source["supported"];
	        this.enabled = source["enabled"];
	        this.running = source["running"];
	        this.message = source["message"];
	        this.recoveryPath = source["recoveryPath"];
	        this.location = source["location"];
	        this.path = source["path"];
	    }
	}
	export class GlobalShortcut {
	    id: string;
	    label: string;
	    combo: string;
	    default_combo: string;
	    active: boolean;
	    error: string;
	
	    static createFrom(source: any = {}) {
	        return new GlobalShortcut(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.label = source["label"];
	        this.combo = source["combo"];
	        this.default_combo = source["default_combo"];
	        this.active = source["active"];
	        this.error = source["error"];
	    }
	}
	export class GlobalShortcutSettings {
	    platform: string;
	    supported: boolean;
	    unsupported_reason: string;
	    shortcuts: GlobalShortcut[];
	
	    static createFrom(source: any = {}) {
	        return new GlobalShortcutSettings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.platform = source["platform"];
	        this.supported = source["supported"];
	        this.unsupported_reason = source["unsupported_reason"];
	        this.shortcuts = this.convertValues(source["shortcuts"], GlobalShortcut);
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
	export class NotificationStatus {
	    supported: boolean;
	    enabled: boolean;
	    state: string;
	    error: string;
	    platform: string;
	
	    static createFrom(source: any = {}) {
	        return new NotificationStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.supported = source["supported"];
	        this.enabled = source["enabled"];
	        this.state = source["state"];
	        this.error = source["error"];
	        this.platform = source["platform"];
	    }
	}
	export class OpenRequests {
	    files: string[];
	    file_sizes: number[];
	    skipped: string[];
	    too_large: string[];
	    links: openrequest.Link[];
	    unsupported_links: string[];
	    paste_clipboard: boolean;
	    edit_clipboard: boolean;
	
	    static createFrom(source: any = {}) {
	        return new OpenRequests(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.files = source["files"];
	        this.file_sizes = source["file_sizes"];
	        this.skipped = source["skipped"];
	        this.too_large = source["too_large"];
	        this.links = this.convertValues(source["links"], openrequest.Link);
	        this.unsupported_links = source["unsupported_links"];
	        this.paste_clipboard = source["paste_clipboard"];
	        this.edit_clipboard = source["edit_clipboard"];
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
	export class OpenWithApp {
	    name: string;
	    path: string;
	    is_default: boolean;
	
	    static createFrom(source: any = {}) {
	        return new OpenWithApp(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.path = source["path"];
	        this.is_default = source["is_default"];
	    }
	}
	export class PasteOption {
	    id: string;
	    label: string;
	    detail: string;
	
	    static createFrom(source: any = {}) {
	        return new PasteOption(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.label = source["label"];
	        this.detail = source["detail"];
	    }
	}
	export class PasteOptions {
	    revision: string;
	    options: PasteOption[];
	
	    static createFrom(source: any = {}) {
	        return new PasteOptions(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.revision = source["revision"];
	        this.options = this.convertValues(source["options"], PasteOption);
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
	export class PluginInfo {
	    id: number;
	    name: string;
	    version: string;
	    description: string;
	    author: string;
	    enabled: boolean;
	    status: string;
	    events: string[];
	    settings: plugin.SettingField[];
	
	    static createFrom(source: any = {}) {
	        return new PluginInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.version = source["version"];
	        this.description = source["description"];
	        this.author = source["author"];
	        this.enabled = source["enabled"];
	        this.status = source["status"];
	        this.events = source["events"];
	        this.settings = this.convertValues(source["settings"], plugin.SettingField);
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
	export class PluginUIAction {
	    plugin_id: number;
	    plugin_name: string;
	    id: string;
	    label: string;
	    icon?: string;
	    async?: boolean;
	    options?: plugin.FormField[];
	    file_types?: string[];
	    max_size?: number;
	
	    static createFrom(source: any = {}) {
	        return new PluginUIAction(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.plugin_id = source["plugin_id"];
	        this.plugin_name = source["plugin_name"];
	        this.id = source["id"];
	        this.label = source["label"];
	        this.icon = source["icon"];
	        this.async = source["async"];
	        this.options = this.convertValues(source["options"], plugin.FormField);
	        this.file_types = source["file_types"];
	        this.max_size = source["max_size"];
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
	export class QuickPasteInfo {
	    raise: boolean;
	    session: number;
	    platform: string;
	    target: string;
	    hint: string;
	
	    static createFrom(source: any = {}) {
	        return new QuickPasteInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.raise = source["raise"];
	        this.session = source["session"];
	        this.platform = source["platform"];
	        this.target = source["target"];
	        this.hint = source["hint"];
	    }
	}
	export class QuickPasteRequest {
	    action: string;
	    session: number;
	    generation: number;
	    query: string;
	    id: number;
	    format?: string;
	    copy_only: boolean;
	
	    static createFrom(source: any = {}) {
	        return new QuickPasteRequest(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.action = source["action"];
	        this.session = source["session"];
	        this.generation = source["generation"];
	        this.query = source["query"];
	        this.id = source["id"];
	        this.format = source["format"];
	        this.copy_only = source["copy_only"];
	    }
	}
	export class QuickPasteResponse {
	    clips?: app.QuickPasteClip[];
	    more?: boolean;
	    options?: PasteOption[];
	    thumbnail?: string;
	
	    static createFrom(source: any = {}) {
	        return new QuickPasteResponse(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.clips = this.convertValues(source["clips"], app.QuickPasteClip);
	        this.more = source["more"];
	        this.options = this.convertValues(source["options"], PasteOption);
	        this.thumbnail = source["thumbnail"];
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
	export class RestoreSelection {
	    manifest?: app.BackupManifest;
	    path: string;
	
	    static createFrom(source: any = {}) {
	        return new RestoreSelection(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.manifest = this.convertValues(source["manifest"], app.BackupManifest);
	        this.path = source["path"];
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
	export class ShareStatus {
	    shares: app.ShareInfo[];
	    follows: app.FollowInfo[];
	    syncs: app.SyncInfo[];
	
	    static createFrom(source: any = {}) {
	        return new ShareStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.shares = this.convertValues(source["shares"], app.ShareInfo);
	        this.follows = this.convertValues(source["follows"], app.FollowInfo);
	        this.syncs = this.convertValues(source["syncs"], app.SyncInfo);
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
	export class UIActionsResponse {
	    lightbox_buttons: PluginUIAction[];
	    card_actions: PluginUIAction[];
	    bulk_actions: PluginUIAction[];
	    global_actions: PluginUIAction[];
	    ready: boolean;
	
	    static createFrom(source: any = {}) {
	        return new UIActionsResponse(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.lightbox_buttons = this.convertValues(source["lightbox_buttons"], PluginUIAction);
	        this.card_actions = this.convertValues(source["card_actions"], PluginUIAction);
	        this.bulk_actions = this.convertValues(source["bulk_actions"], PluginUIAction);
	        this.global_actions = this.convertValues(source["global_actions"], PluginUIAction);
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
	export class UpdateResult {
	    success: boolean;
	    needs_review: boolean;
	    preview?: plugin.PluginPreview;
	    plugin_info?: PluginInfo;
	    error?: string;
	
	    static createFrom(source: any = {}) {
	        return new UpdateResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.success = source["success"];
	        this.needs_review = source["needs_review"];
	        this.preview = this.convertValues(source["preview"], plugin.PluginPreview);
	        this.plugin_info = this.convertValues(source["plugin_info"], PluginInfo);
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

}

export namespace openrequest {
	
	export class Link {
	    kind: string;
	    clip_id?: number;
	    url: string;
	
	    static createFrom(source: any = {}) {
	        return new Link(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.clip_id = source["clip_id"];
	        this.url = source["url"];
	    }
	}

}

export namespace plugin {
	
	export class ModalData {
	    plugin_id: number;
	    title: string;
	    content: string;
	    format: string;
	    copy_data?: string;
	    paste_data?: string;
	    paste_data_base64?: boolean;
	    paste_name?: string;
	    paste_content_type?: string;
	
	    static createFrom(source: any = {}) {
	        return new ModalData(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.plugin_id = source["plugin_id"];
	        this.title = source["title"];
	        this.content = source["content"];
	        this.format = source["format"];
	        this.copy_data = source["copy_data"];
	        this.paste_data = source["paste_data"];
	        this.paste_data_base64 = source["paste_data_base64"];
	        this.paste_name = source["paste_name"];
	        this.paste_content_type = source["paste_content_type"];
	    }
	}
	export class ActionResult {
	    success: boolean;
	    error?: string;
	    result_clip_id?: number;
	    modal?: ModalData;
	
	    static createFrom(source: any = {}) {
	        return new ActionResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.success = source["success"];
	        this.error = source["error"];
	        this.result_clip_id = source["result_clip_id"];
	        this.modal = this.convertValues(source["modal"], ModalData);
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
	export class Choice {
	    value: string;
	    label: string;
	
	    static createFrom(source: any = {}) {
	        return new Choice(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.value = source["value"];
	        this.label = source["label"];
	    }
	}
	export class FilesystemPerms {
	    Read: boolean;
	    Write: boolean;
	
	    static createFrom(source: any = {}) {
	        return new FilesystemPerms(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.Read = source["Read"];
	        this.Write = source["Write"];
	    }
	}
	export class FormField {
	    id: string;
	    type: string;
	    label: string;
	    required?: boolean;
	    default?: any;
	    choices?: Choice[];
	    source?: string;
	    min?: number;
	    max?: number;
	    step?: number;
	
	    static createFrom(source: any = {}) {
	        return new FormField(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.type = source["type"];
	        this.label = source["label"];
	        this.required = source["required"];
	        this.default = source["default"];
	        this.choices = this.convertValues(source["choices"], Choice);
	        this.source = source["source"];
	        this.min = source["min"];
	        this.max = source["max"];
	        this.step = source["step"];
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
	
	export class URLSettingPreview {
	    key: string;
	    label: string;
	    methods: string[];
	
	    static createFrom(source: any = {}) {
	        return new URLSettingPreview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.label = source["label"];
	        this.methods = source["methods"];
	    }
	}
	export class PluginPreview {
	    name: string;
	    version: string;
	    description: string;
	    author: string;
	    network: Record<string, Array<string>>;
	    filesystem: FilesystemPerms;
	    clipboard: boolean;
	    events: string[];
	    source: string;
	    url_settings?: URLSettingPreview[];
	
	    static createFrom(source: any = {}) {
	        return new PluginPreview(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.name = source["name"];
	        this.version = source["version"];
	        this.description = source["description"];
	        this.author = source["author"];
	        this.network = source["network"];
	        this.filesystem = this.convertValues(source["filesystem"], FilesystemPerms);
	        this.clipboard = source["clipboard"];
	        this.events = source["events"];
	        this.source = source["source"];
	        this.url_settings = this.convertValues(source["url_settings"], URLSettingPreview);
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
	export class PluginUpdateInfo {
	    plugin_id: number;
	    current_version: string;
	    new_version: string;
	    has_permission_changes: boolean;
	
	    static createFrom(source: any = {}) {
	        return new PluginUpdateInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.plugin_id = source["plugin_id"];
	        this.current_version = source["current_version"];
	        this.new_version = source["new_version"];
	        this.has_permission_changes = source["has_permission_changes"];
	    }
	}
	export class SettingField {
	    key: string;
	    type: string;
	    label: string;
	    description?: string;
	    default?: any;
	    options?: string[];
	    source?: string;
	    grants_network?: string[];
	
	    static createFrom(source: any = {}) {
	        return new SettingField(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.key = source["key"];
	        this.type = source["type"];
	        this.label = source["label"];
	        this.description = source["description"];
	        this.default = source["default"];
	        this.options = source["options"];
	        this.source = source["source"];
	        this.grants_network = source["grants_network"];
	    }
	}

}

