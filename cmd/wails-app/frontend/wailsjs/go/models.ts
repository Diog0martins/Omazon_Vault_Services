export namespace main {
	
	export class FileVersion {
	    id: string;
	    version: number;
	    createdAt: string;
	
	    static createFrom(source: any = {}) {
	        return new FileVersion(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.version = source["version"];
	        this.createdAt = source["createdAt"];
	    }
	}
	export class PublicLink {
	    url: string;
	    expiresAt?: string;
	
	    static createFrom(source: any = {}) {
	        return new PublicLink(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.url = source["url"];
	        this.expiresAt = source["expiresAt"];
	    }
	}
	export class SessionStatus {
	    authenticated: boolean;
	    unlocked: boolean;
	    email?: string;
	    name?: string;
	    expiresAt?: string;
	    role?: string;
	
	    static createFrom(source: any = {}) {
	        return new SessionStatus(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.authenticated = source["authenticated"];
	        this.unlocked = source["unlocked"];
	        this.email = source["email"];
	        this.name = source["name"];
	        this.expiresAt = source["expiresAt"];
	        this.role = source["role"];
	    }
	}
	export class VaultFile {
	    id: string;
	    name: string;
	    size: number;
	    createdAt: string;
	    mimeType?: string;
	    shared?: boolean;
	    ownerEmail?: string;
	    version?: number;
	
	    static createFrom(source: any = {}) {
	        return new VaultFile(source);
	    }
	
	    constructor(source: any = {}) {
	        if ('string' === typeof source) source = JSON.parse(source);
	        this.id = source["id"];
	        this.name = source["name"];
	        this.size = source["size"];
	        this.createdAt = source["createdAt"];
	        this.mimeType = source["mimeType"];
	        this.shared = source["shared"];
	        this.ownerEmail = source["ownerEmail"];
	        this.version = source["version"];
	    }
	}

}

