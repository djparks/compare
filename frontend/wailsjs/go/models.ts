export namespace rules {
	
	export class Options {
	    ignoreCase: boolean;
	    ignoreLeadingSpace: boolean;
	    ignoreTrailingSpace: boolean;
	    ignoreSpaceChange: boolean;
	    ignoreAllSpace: boolean;
	    ignoreBlankLines: boolean;
	    ignoreLineEndings: boolean;
	
	    static createFrom(source: any = {}) {
	        return new Options(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.ignoreCase = source["ignoreCase"];
	        this.ignoreLeadingSpace = source["ignoreLeadingSpace"];
	        this.ignoreTrailingSpace = source["ignoreTrailingSpace"];
	        this.ignoreSpaceChange = source["ignoreSpaceChange"];
	        this.ignoreAllSpace = source["ignoreAllSpace"];
	        this.ignoreBlankLines = source["ignoreBlankLines"];
	        this.ignoreLineEndings = source["ignoreLineEndings"];
	    }
	}

}

export namespace settings {
	
	export class Recent {
	    kind: string;
	    left: string;
	    right: string;
	    // Go type: time
	    when: any;
	
	    static createFrom(source: any = {}) {
	        return new Recent(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.left = source["left"];
	        this.right = source["right"];
	        this.when = this.convertValues(source["when"], null);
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
	export class Settings {
	    version: number;
	    theme: string;
	    fontFamily: string;
	    fontSize: number;
	    tabWidth: number;
	    compare: rules.Options;
	    algorithm: string;
	    intraline: string;
	    fallbackEncoding: string;
	    wordWrap: boolean;
	    showWhitespace: boolean;
	    lineDetails: boolean;
	    contextLines: number;
	
	    static createFrom(source: any = {}) {
	        return new Settings(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.version = source["version"];
	        this.theme = source["theme"];
	        this.fontFamily = source["fontFamily"];
	        this.fontSize = source["fontSize"];
	        this.tabWidth = source["tabWidth"];
	        this.compare = this.convertValues(source["compare"], rules.Options);
	        this.algorithm = source["algorithm"];
	        this.intraline = source["intraline"];
	        this.fallbackEncoding = source["fallbackEncoding"];
	        this.wordWrap = source["wordWrap"];
	        this.showWhitespace = source["showWhitespace"];
	        this.lineDetails = source["lineDetails"];
	        this.contextLines = source["contextLines"];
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

export namespace ui {
	
	export class RowSpans {
	    row: number;
	    left?: number[][];
	    right?: number[][];
	
	    static createFrom(source: any = {}) {
	        return new RowSpans(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.row = source["row"];
	        this.left = source["left"];
	        this.right = source["right"];
	    }
	}
	export class DiffData {
	    rows: number[][];
	    spans: RowSpans[];
	    hunks: number[][];
	    identical: boolean;
	    algorithm: string;
	    diffMillis: number;
	    leftDirty: boolean;
	    rightDirty: boolean;
	
	    static createFrom(source: any = {}) {
	        return new DiffData(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.rows = source["rows"];
	        this.spans = this.convertValues(source["spans"], RowSpans);
	        this.hunks = source["hunks"];
	        this.identical = source["identical"];
	        this.algorithm = source["algorithm"];
	        this.diffMillis = source["diffMillis"];
	        this.leftDirty = source["leftDirty"];
	        this.rightDirty = source["rightDirty"];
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
	export class FileInfo {
	    path: string;
	    name: string;
	    size: number;
	    modTime: string;
	    binary: boolean;
	    encoding: string;
	    bom: boolean;
	    lineEnding: string;
	    mixedLineEndings: boolean;
	    lines: number;
	
	    static createFrom(source: any = {}) {
	        return new FileInfo(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.path = source["path"];
	        this.name = source["name"];
	        this.size = source["size"];
	        this.modTime = source["modTime"];
	        this.binary = source["binary"];
	        this.encoding = source["encoding"];
	        this.bom = source["bom"];
	        this.lineEnding = source["lineEnding"];
	        this.mixedLineEndings = source["mixedLineEndings"];
	        this.lines = source["lines"];
	    }
	}
	export class FormatChange {
	    info: FileInfo;
	    dirty: boolean;
	    diff?: DiffData;
	
	    static createFrom(source: any = {}) {
	        return new FormatChange(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.info = this.convertValues(source["info"], FileInfo);
	        this.dirty = source["dirty"];
	        this.diff = this.convertValues(source["diff"], DiffData);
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
	export class TabSpec {
	    kind: string;
	    left: string;
	    right: string;
	
	    static createFrom(source: any = {}) {
	        return new TabSpec(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.kind = source["kind"];
	        this.left = source["left"];
	        this.right = source["right"];
	    }
	}
	export class InitialState {
	    tabs: TabSpec[];
	    homeLeft: string;
	    warning: string;
	    version: string;
	
	    static createFrom(source: any = {}) {
	        return new InitialState(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.tabs = this.convertValues(source["tabs"], TabSpec);
	        this.homeLeft = source["homeLeft"];
	        this.warning = source["warning"];
	        this.version = source["version"];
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
	export class LineSpans {
	    left: number[][];
	    right: number[][];
	
	    static createFrom(source: any = {}) {
	        return new LineSpans(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.left = source["left"];
	        this.right = source["right"];
	    }
	}
	
	export class SaveResult {
	    info: FileInfo;
	    dirty: boolean;
	
	    static createFrom(source: any = {}) {
	        return new SaveResult(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.info = this.convertValues(source["info"], FileInfo);
	        this.dirty = source["dirty"];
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
	
	export class TextEdit {
	    left?: string;
	    right?: string;
	
	    static createFrom(source: any = {}) {
	        return new TextEdit(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.left = source["left"];
	        this.right = source["right"];
	    }
	}
	export class TextView {
	    id: number;
	    left: FileInfo;
	    right: FileInfo;
	    leftLines: string[];
	    rightLines: string[];
	    rows: number[][];
	    spans: RowSpans[];
	    hunks: number[][];
	    identical: boolean;
	    algorithm: string;
	    diffMillis: number;
	    leftDirty: boolean;
	    rightDirty: boolean;
	
	    static createFrom(source: any = {}) {
	        return new TextView(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.left = this.convertValues(source["left"], FileInfo);
	        this.right = this.convertValues(source["right"], FileInfo);
	        this.leftLines = source["leftLines"];
	        this.rightLines = source["rightLines"];
	        this.rows = source["rows"];
	        this.spans = this.convertValues(source["spans"], RowSpans);
	        this.hunks = source["hunks"];
	        this.identical = source["identical"];
	        this.algorithm = source["algorithm"];
	        this.diffMillis = source["diffMillis"];
	        this.leftDirty = source["leftDirty"];
	        this.rightDirty = source["rightDirty"];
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

