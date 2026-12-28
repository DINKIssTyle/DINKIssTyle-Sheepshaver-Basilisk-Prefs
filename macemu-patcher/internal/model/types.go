package model

// PlatformInfo describes the host operating system and architecture.
type PlatformInfo struct {
	OS           string `json:"os"`           // "darwin", "linux", "windows"
	Arch         string `json:"arch"`         // "arm64", "amd64", etc.
	DefaultWork  string `json:"defaultWork"`  // Default workspace path for macemu
	CPUCount     int    `json:"cpuCount"`
	Distro       string `json:"distro"`       // Linux distro / package manager if applicable
	MSYS2Path    string `json:"msys2Path"`    // Detected MSYS2 root on Windows
	XcodeVersion string `json:"xcodeVersion"` // Detected Xcode version on macOS
}

// ToolCheck represents a single required compiler/library dependency check.
type ToolCheck struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Required    bool   `json:"required"`
	Installed   bool   `json:"installed"`
	Version     string `json:"version"`
	Path        string `json:"path"`
	Hint        string `json:"hint"`
	CanAutoFix  bool   `json:"canAutoFix"`
}

// ToolchainStatus aggregates all checks for the current OS.
type ToolchainStatus struct {
	Platform       PlatformInfo `json:"platform"`
	Checks         []ToolCheck  `json:"checks"`
	AllReady       bool         `json:"allReady"`
	InstallCommand string       `json:"installCommand"`
	WinArch        string       `json:"winArch"` // "mingw64" or "mingw32"
}

// RepoStatus describes the state of the local macemu git repository.
type RepoStatus struct {
	Exists         bool   `json:"exists"`
	Path           string `json:"path"`
	RemoteURL      string `json:"remoteUrl"`
	Branch         string `json:"branch"`
	CommitHash     string `json:"commitHash"`
	CommitMessage  string `json:"commitMessage"`
	CommitDate     string `json:"commitDate"`
	Dirty          bool   `json:"dirty"`
	HasBasiliskII  bool   `json:"hasBasiliskII"`
	HasSheepShaver bool   `json:"hasSheepShaver"`
	HasBackup      bool   `json:"hasBackup"`
}

// PatchOptions controls which patches to analyze/apply.
type PatchOptions struct {
	RepoPath            string `json:"repoPath"`
	TargetOS            string `json:"targetOs"`            // "" = host OS, or "linux"/"darwin"/"windows"
	EnableShader        bool   `json:"enableShader"`        // Shader patch for BasiliskII & SheepShaver
	EnableBasiliskClip  bool   `json:"enableBasiliskClip"`  // BasiliskII SDL multi-encoding clipboard
	EnableSheepClip     bool   `json:"enableSheepClip"`     // SheepShaver Mac->Host SDL clipboard
	TargetBasiliskII    bool   `json:"targetBasiliskII"`
	TargetSheepShaver   bool   `json:"targetSheepShaver"`
}

// MatchStatus indicates how a semantic patch rule matched the upstream source.
type MatchStatus string

const (
	StatusExact          MatchStatus = "EXACT"
	StatusFuzzy          MatchStatus = "FUZZY"
	StatusAlreadyApplied MatchStatus = "ALREADY_APPLIED"
	StatusCreateNew      MatchStatus = "CREATE_NEW"
	StatusSkipped        MatchStatus = "SKIPPED"
	StatusConflict       MatchStatus = "CONFLICT"
)

// RuleResult is the analysis/apply outcome of one semantic rule.
type RuleResult struct {
	RuleID      string      `json:"ruleId"`
	Category    string      `json:"category"` // "shader", "clipboard"
	Emulator    string      `json:"emulator"` // "BasiliskII", "SheepShaver", "Shared"
	FilePath    string      `json:"filePath"` // Relative to repo root
	Description string      `json:"description"`
	Status      MatchStatus `json:"status"`
	Message     string      `json:"message"`
	AnchorInfo  string      `json:"anchorInfo"`
}

// FilePatchPreview aggregates all changes to a single file with unified diff.
type FilePatchPreview struct {
	FilePath    string       `json:"filePath"`
	Status      MatchStatus  `json:"status"`
	Diff        string       `json:"diff"`
	Rules       []RuleResult `json:"rules"`
	IsNewFile   bool         `json:"isNewFile"`
}

// PatchAnalysisReport is returned by Analyze() and Apply().
type PatchAnalysisReport struct {
	RepoPath       string             `json:"repoPath"`
	TargetOS       string             `json:"targetOs"`
	Files          []FilePatchPreview `json:"files"`
	ExactCount     int                `json:"exactCount"`
	FuzzyCount     int                `json:"fuzzyCount"`
	AppliedCount   int                `json:"appliedCount"`
	NewFileCount   int                `json:"newFileCount"`
	ConflictCount  int                `json:"conflictCount"`
	CanApply       bool               `json:"canApply"`
	Applied        bool               `json:"applied"`
	BackupDir      string             `json:"backupDir"`
	Summary        string             `json:"summary"`
}

// BuildConfig configures compiling BasiliskII and/or SheepShaver.
type BuildConfig struct {
	RepoPath          string `json:"repoPath"`
	OutputDir         string `json:"outputDir"`
	BuildBasiliskII   bool   `json:"buildBasiliskII"`
	BuildSheepShaver  bool   `json:"buildSheepShaver"`
	EnableJIT         bool   `json:"enableJit"`
	EnableGTK         bool   `json:"enableGtk"`
	CleanBuild        bool   `json:"cleanBuild"`
	Jobs              int    `json:"jobs"`
	WinArch           string `json:"winArch"`   // "mingw64" or "mingw32"
	MSYS2Path         string `json:"msys2Path"` // Override on Windows
	BundleShaders     bool   `json:"bundleShaders"`
}

// BuildArtifact describes a produced executable or app bundle.
type BuildArtifact struct {
	Emulator string `json:"emulator"`
	Name     string `json:"name"`
	Path     string `json:"path"`
	Size     int64  `json:"size"`
}

// BuildResult summarizes a completed build run.
type BuildResult struct {
	Success   bool            `json:"success"`
	OutputDir string          `json:"outputDir"`
	Artifacts []BuildArtifact `json:"artifacts"`
	Error     string          `json:"error"`
	Duration  string          `json:"duration"`
}

// LogEvent is emitted to the frontend over Wails3 events.
type LogEvent struct {
	Source  string `json:"source"`  // "toolchain", "git", "patch", "build"
	Level   string `json:"level"`   // "info", "warn", "error", "success"
	Message string `json:"message"`
}
