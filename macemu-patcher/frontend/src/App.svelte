<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { Events } from '@wailsio/runtime';
  import * as PatcherService from '../bindings/github.com/DINKIssTyle/macemu-patcher/internal/services/patcherservice';
  import type {
    ToolchainStatus,
    RepoStatus,
    PatchAnalysisReport,
    FilePatchPreview,
    BuildResult,
    LogEvent,
  } from '../bindings/github.com/DINKIssTyle/macemu-patcher/internal/model/models';
  import { dict, type Lang } from './lib/i18n';

  let lang = $state<Lang>('ko');
  let t = $derived(dict[lang]);
  let activeStep = $state(1);
  let showLogDrawer = $state(true);

  // Step 1: Toolchain
  let toolchain = $state<ToolchainStatus | null>(null);
  let winArch = $state('mingw64');
  let msys2Path = $state('');
  let installingTools = $state(false);

  // Step 2: Source
  let repoURL = $state('https://github.com/kanjitalk755/macemu.git');
  let repoPath = $state('');
  let branch = $state('');
  let repoStatus = $state<RepoStatus | null>(null);
  let syncingRepo = $state(false);

  // Step 3: Active Patcher
  let targetBasiliskII = $state(true);
  let targetSheepShaver = $state(true);
  let enableShader = $state(true);
  let enableBasiliskClip = $state(false);
  let enableSheepClip = $state(false);
  let patchReport = $state<PatchAnalysisReport | null>(null);
  let selectedFile = $state<FilePatchPreview | null>(null);
  let patchingBusy = $state(false);

  // Step 4: Build
  let buildBasiliskII = $state(true);
  let buildSheepShaver = $state(true);
  let enableJit = $state(true);
  let enableGtk = $state(true);
  let cleanBuild = $state(false);
  let bundleShaders = $state(true);
  let jobs = $state(4);
  let outputDir = $state('');
  let isBuilding = $state(false);
  let buildResult = $state<BuildResult | null>(null);

  // Logs
  let logs = $state<Array<{ time: string; source: string; level: string; message: string }>>([]);
  let logEl = $state<HTMLElement | null>(null);

  let hostOS = $derived(toolchain?.platform.os ?? '');

  function pushLog(source: string, level: string, message: string) {
    const now = new Date().toTimeString().slice(0, 8);
    logs = [...logs.slice(-600), { time: now, source, level, message }];
    tick().then(() => {
      if (logEl) logEl.scrollTop = logEl.scrollHeight;
    });
  }

  onMount(() => {
    Events.On('app:log', (ev: any) => {
      const d = ev.data as LogEvent;
      if (d) pushLog(d.source || 'app', d.level || 'info', d.message || '');
    });
    Events.On('build:done', (ev: any) => {
      const res = ev.data as BuildResult;
      buildResult = res;
      isBuilding = false;
    });

    (async () => {
      try {
        repoURL = await PatcherService.GetDefaultRepoURL();
      } catch {}
      await refreshToolchain();
      if (toolchain) {
        repoPath = toolchain.platform.defaultWork;
        jobs = Math.max(1, toolchain.platform.cpuCount || 4);
        if (toolchain.platform.os === 'linux') {
          enableBasiliskClip = true;
        }
        if (toolchain.platform.msys2Path) {
          msys2Path = toolchain.platform.msys2Path;
        }
        await refreshRepo();
      }
    })();
  });

  async function refreshToolchain() {
    try {
      toolchain = await PatcherService.CheckToolchain(winArch, msys2Path);
    } catch (e: any) {
      pushLog('toolchain', 'error', String(e));
    }
  }

  async function handleAutoInstall() {
    installingTools = true;
    showLogDrawer = true;
    try {
      await PatcherService.AutoInstallToolchain(winArch, msys2Path);
      await refreshToolchain();
    } catch (e: any) {
      pushLog('toolchain', 'error', String(e));
    } finally {
      installingTools = false;
    }
  }

  async function refreshRepo() {
    if (!repoPath) return;
    try {
      repoStatus = await PatcherService.InspectRepo(repoPath);
    } catch (e: any) {
      pushLog('git', 'error', String(e));
    }
  }

  async function handleCloneOrUpdate() {
    syncingRepo = true;
    showLogDrawer = true;
    try {
      repoStatus = await PatcherService.CloneOrUpdateRepo(repoURL, repoPath, branch);
    } catch (e: any) {
      pushLog('git', 'error', String(e));
    } finally {
      syncingRepo = false;
    }
  }

  async function handleResetRepo() {
    syncingRepo = true;
    try {
      repoStatus = await PatcherService.ResetRepo(repoPath);
      patchReport = null;
      selectedFile = null;
    } catch (e: any) {
      pushLog('git', 'error', String(e));
    } finally {
      syncingRepo = false;
    }
  }

  function currentPatchOpts() {
    return {
      repoPath,
      targetOs: hostOS || '',
      enableShader,
      enableBasiliskClip: hostOS !== 'darwin' && enableBasiliskClip,
      enableSheepClip: hostOS !== 'darwin' && enableSheepClip,
      targetBasiliskII,
      targetSheepShaver,
    };
  }

  async function handleAnalyze() {
    patchingBusy = true;
    try {
      const rep = await PatcherService.AnalyzePatches(currentPatchOpts());
      patchReport = rep;
      selectedFile = rep?.files?.[0] ?? null;
    } catch (e: any) {
      pushLog('patch', 'error', String(e));
    } finally {
      patchingBusy = false;
    }
  }

  async function handleApply() {
    patchingBusy = true;
    try {
      const rep = await PatcherService.ApplyPatches(currentPatchOpts());
      patchReport = rep;
      selectedFile = rep?.files?.[0] ?? null;
      await refreshRepo();
    } catch (e: any) {
      pushLog('patch', 'error', String(e));
    } finally {
      patchingBusy = false;
    }
  }

  async function handleRollback() {
    patchingBusy = true;
    try {
      await PatcherService.RollbackPatches(repoPath);
      await refreshRepo();
      await handleAnalyze();
    } catch (e: any) {
      pushLog('patch', 'error', String(e));
    } finally {
      patchingBusy = false;
    }
  }

  async function handleStartBuild() {
    isBuilding = true;
    showLogDrawer = true;
    buildResult = null;
    try {
      await PatcherService.StartBuild({
        repoPath,
        outputDir,
        buildBasiliskII,
        buildSheepShaver,
        enableJit,
        enableGtk,
        cleanBuild,
        jobs,
        winArch,
        msys2Path,
        bundleShaders,
      });
    } catch (e: any) {
      isBuilding = false;
      pushLog('build', 'error', String(e));
    }
  }

  async function handleCancelBuild() {
    await PatcherService.CancelBuild();
  }

  async function openOutFolder(p: string) {
    try {
      await PatcherService.OpenFolder(p);
    } catch (e: any) {
      pushLog('app', 'error', String(e));
    }
  }

  function formatBytes(n: number): string {
    if (!n) return '0 B';
    const units = ['B', 'KB', 'MB', 'GB'];
    let i = 0;
    let v = n;
    while (v >= 1024 && i < units.length - 1) {
      v /= 1024;
      i++;
    }
    return `${v.toFixed(1)} ${units[i]}`;
  }

  function statusClass(s: string): string {
    switch (s) {
      case 'EXACT':
      case 'CREATE_NEW':
        return 'badge-ok';
      case 'FUZZY':
        return 'badge-warn';
      case 'ALREADY_APPLIED':
        return 'badge-info';
      case 'CONFLICT':
        return 'badge-err';
      default:
        return 'badge-muted';
    }
  }

  function diffLineClass(line: string): string {
    if (line.startsWith('+') && !line.startsWith('+++')) return 'diff-add';
    if (line.startsWith('-') && !line.startsWith('---')) return 'diff-del';
    if (line.startsWith('@@')) return 'diff-hunk';
    return '';
  }
</script>

<div class="shell">
  <!-- Top Bar (48px, #181818, macOS traffic light inset) -->
  <header class="top-bar" style="--wails-draggable: drag;">
    <div class="brand-area">
      <span class="brand-title">{t.appTitle}</span>
    </div>

    <div class="top-actions" style="--wails-draggable: no-drag;">
      {#if toolchain}
        <span class="os-pill tabular">{toolchain.platform.os}/{toolchain.platform.arch}</span>
      {/if}
      <button class="ghost-btn" onclick={() => (lang = lang === 'ko' ? 'en' : 'ko')}>
        {lang === 'ko' ? 'EN' : '한국어'}
      </button>
    </div>
  </header>

  <!-- Main Workspace (Left Step Sidebar + Content Views) -->
  <div class="workspace">
    <aside class="sidebar" aria-label="Workflow steps">
      <button class={['nav-item', activeStep === 1 && 'active']} onclick={() => (activeStep = 1)}>
        <span class={['dot', toolchain?.allReady && 'dot-ok', toolchain && !toolchain.allReady && 'dot-warn']}></span>
        <span>{t.step1}</span>
      </button>
      <button class={['nav-item', activeStep === 2 && 'active']} onclick={() => (activeStep = 2)}>
        <span class={['dot', repoStatus?.exists && 'dot-ok']}></span>
        <span>{t.step2}</span>
      </button>
      <button class={['nav-item', activeStep === 3 && 'active']} onclick={() => (activeStep = 3)}>
        <span class={['dot', patchReport?.applied && 'dot-ok', (patchReport?.conflictCount ?? 0) > 0 && 'dot-err']}></span>
        <span>{t.step3}</span>
      </button>
      <button class={['nav-item', activeStep === 4 && 'active']} onclick={() => (activeStep = 4)}>
        <span class={['dot', buildResult?.success && 'dot-ok', isBuilding && 'dot-warn']}></span>
        <span>{t.step4}</span>
      </button>
    </aside>

    <main class="views-container">
    {#if activeStep === 1}
      <section class="panel scroll-view">
        <div class="panel-header">
          <h2>{t.step1}</h2>
          <div class="btn-row">
            <button onclick={refreshToolchain}>{t.recheck}</button>
            <button class="primary" disabled={installingTools || toolchain?.allReady} onclick={handleAutoInstall}>
              {installingTools ? t.installing : t.autoInstall}
            </button>
          </div>
        </div>

        {#if hostOS === 'windows'}
          <div class="card form-grid">
            <label>
              <span>{t.winArchLabel}</span>
              <select bind:value={winArch} onchange={refreshToolchain}>
                <option value="mingw64">64-bit (mingw64 / x86_64)</option>
                <option value="mingw32">32-bit (mingw32 / i686)</option>
              </select>
            </label>
            <label>
              <span>{t.msys2PathLabel}</span>
              <input type="text" bind:value={msys2Path} placeholder="C:\msys64" onchange={refreshToolchain} />
            </label>
          </div>
        {/if}

        <div class="card check-list">
          {#if toolchain}
            {#each toolchain.checks as chk}
              <div class="check-row">
                <div class="check-left">
                  <span class={['badge', chk.installed ? 'badge-ok' : chk.required ? 'badge-err' : 'badge-warn']}>
                    {chk.installed ? t.ready : t.missing}
                  </span>
                  <div>
                    <div class="check-name">
                      {chk.name}
                      <span class="tag">{chk.required ? t.required : t.optional}</span>
                    </div>
                    <div class="check-meta selectable">{chk.installed ? (chk.version || chk.path) : chk.hint}</div>
                  </div>
                </div>
              </div>
            {/each}
          {/if}
        </div>

        {#if toolchain?.installCommand}
          <div class="card">
            <div class="label-sm">{t.installCmdHint}</div>
            <pre class="code-line">{toolchain.installCommand}</pre>
          </div>
        {/if}
      </section>

    {:else if activeStep === 2}
      <section class="panel scroll-view">
        <div class="panel-header">
          <h2>{t.step2}</h2>
          <div class="btn-row">
            <button onclick={refreshRepo} disabled={syncingRepo}>{t.inspectRepo}</button>
            <button class="danger" onclick={handleResetRepo} disabled={syncingRepo || !repoStatus?.exists}>{t.resetRepo}</button>
            <button class="primary" onclick={handleCloneOrUpdate} disabled={syncingRepo}>{t.cloneOrUpdate}</button>
          </div>
        </div>

        <div class="card form-stack">
          <label>
            <span>{t.repoUrl}</span>
            <input type="text" bind:value={repoURL} />
          </label>
          <div class="form-grid">
            <label>
              <span>{t.repoPath}</span>
              <input type="text" bind:value={repoPath} onchange={refreshRepo} />
            </label>
            <label>
              <span>{t.branch}</span>
              <input type="text" bind:value={branch} placeholder="master" />
            </label>
          </div>
        </div>

        <div class="card">
          {#if repoStatus?.exists}
            <div class="kv-grid">
              <div><span class="k">{t.commit}</span><span class="v mono selectable">{repoStatus.commitHash || '-'} ({repoStatus.branch || '-'})</span></div>
              <div><span class="k">{t.workingTree}</span><span class="v">{repoStatus.dirty ? t.modified : t.clean}</span></div>
              <div><span class="k">Basilisk II</span><span class="v">{repoStatus.hasBasiliskII ? '✓' : '✗'}</span></div>
              <div><span class="k">SheepShaver</span><span class="v">{repoStatus.hasSheepShaver ? '✓' : '✗'}</span></div>
            </div>
            {#if repoStatus.commitMessage}
              <div class="commit-msg selectable">{repoStatus.commitMessage} <span class="muted">({repoStatus.commitDate})</span></div>
            {/if}
            {#if repoStatus.hasBackup}
              <div class="info-banner">{t.backupAvailable}</div>
            {/if}
          {:else}
            <div class="empty-msg">{t.repoNotCloned}</div>
          {/if}
        </div>
      </section>

    {:else if activeStep === 3}
      <section class="panel panel-fill">
        <div class="panel-header">
          <h2>{t.step3}</h2>
          <div class="btn-row">
            {#if repoStatus?.hasBackup}
              <button class="danger" onclick={handleRollback} disabled={patchingBusy}>{t.rollbackBtn}</button>
            {/if}
            <button onclick={handleAnalyze} disabled={patchingBusy || !repoStatus?.exists}>
              {patchingBusy ? t.analyzing : t.analyzeBtn}
            </button>
            <button class="primary" onclick={handleApply} disabled={patchingBusy || !patchReport?.canApply}>
              {patchingBusy ? t.applying : t.applyBtn}
            </button>
          </div>
        </div>

        <div class="card options-box">
          <div class="opt-row">
            <span class="label-sm">{t.patchTargets}</span>
            <label class="chk"><input type="checkbox" bind:checked={targetBasiliskII} /> Basilisk II</label>
            <label class="chk"><input type="checkbox" bind:checked={targetSheepShaver} /> SheepShaver</label>
          </div>

          <div class="opt-col">
            <label class="chk-card">
              <input type="checkbox" bind:checked={enableShader} />
              <div>
                <div class="chk-title">{t.shaderPatch}</div>
                <div class="chk-desc">{t.shaderDesc}</div>
              </div>
            </label>

            {#if hostOS === 'darwin'}
              <div class="info-banner">{t.macClipNote}</div>
            {:else}
              <label class="chk-card">
                <input type="checkbox" bind:checked={enableBasiliskClip} disabled={!targetBasiliskII} />
                <div>
                  <div class="chk-title">{t.b2ClipPatch}</div>
                  <div class="chk-desc">{t.b2ClipDesc}</div>
                </div>
              </label>
              <label class="chk-card">
                <input type="checkbox" bind:checked={enableSheepClip} disabled={!targetSheepShaver} />
                <div>
                  <div class="chk-title">{t.ssClipPatch}</div>
                  <div class="chk-desc">{t.ssClipDesc}</div>
                </div>
              </label>
            {/if}
          </div>
        </div>

        {#if patchReport}
          {#if patchReport.conflictCount > 0}
            <div class="err-banner">{t.conflictWarning}</div>
          {/if}
          <div class="diff-split">
            <div class="file-list">
              {#each patchReport.files as f}
                <button
                  class={['file-item', selectedFile?.filePath === f.filePath && 'selected']}
                  onclick={() => (selectedFile = f)}
                >
                  <span class={['badge', statusClass(f.status)]}>{f.status}</span>
                  <span class="file-path">{f.filePath}</span>
                </button>
              {/each}
            </div>
            <div class="diff-pane">
              {#if selectedFile}
                <div class="rules-strip">
                  {#each selectedFile.rules as r}
                    <div class="rule-line">
                      <span class={['badge', statusClass(r.status)]}>{r.status}</span>
                      <span>{r.description}</span>
                      {#if r.anchorInfo}<span class="muted mono">@{r.anchorInfo}</span>{/if}
                      <span class="muted">— {r.message}</span>
                    </div>
                  {/each}
                </div>
                {#if selectedFile.diff}
                  <pre class="diff-code">{#each selectedFile.diff.split('\n') as line}<span class={diffLineClass(line)}>{line + '\n'}</span>{/each}</pre>
                {:else}
                  <div class="empty-msg">{t.noDiff}</div>
                {/if}
              {/if}
            </div>
          </div>
        {:else}
          <div class="card empty-msg">{t.noAnalysisYet}</div>
        {/if}
      </section>

    {:else if activeStep === 4}
      <section class="panel scroll-view">
        <div class="panel-header">
          <h2>{t.step4}</h2>
          <div class="btn-row">
            {#if isBuilding}
              <button class="danger" onclick={handleCancelBuild}>{t.cancelBuild}</button>
            {:else}
              <button class="primary" onclick={handleStartBuild} disabled={!repoStatus?.exists || (!buildBasiliskII && !buildSheepShaver)}>
                {t.startBuild}
              </button>
            {/if}
          </div>
        </div>

        <div class="card form-stack">
          <div class="opt-row">
            <span class="label-sm">{t.buildTargets}</span>
            <label class="chk"><input type="checkbox" bind:checked={buildBasiliskII} /> Basilisk II</label>
            <label class="chk"><input type="checkbox" bind:checked={buildSheepShaver} /> SheepShaver</label>
          </div>
          <div class="opt-row">
            <label class="chk"><input type="checkbox" bind:checked={enableJit} /> {t.enableJit}</label>
            {#if hostOS === 'linux'}
              <label class="chk"><input type="checkbox" bind:checked={enableGtk} /> {t.enableGtk}</label>
            {/if}
            <label class="chk"><input type="checkbox" bind:checked={cleanBuild} /> {t.cleanBuild}</label>
            <label class="chk"><input type="checkbox" bind:checked={bundleShaders} /> {t.bundleShaders}</label>
          </div>
          <div class="form-grid">
            <label>
              <span>{t.outputDirLabel}</span>
              <input type="text" bind:value={outputDir} placeholder="(auto: <work>/output/<os>-<arch>)" />
            </label>
            <label>
              <span>{t.jobsLabel}</span>
              <input type="number" min="1" max="64" bind:value={jobs} class="tabular" />
            </label>
          </div>
        </div>

        {#if buildResult}
          <div class="card">
            <div class="panel-header" style="margin-bottom: 10px;">
              <div>
                <span class={['badge', buildResult.success ? 'badge-ok' : 'badge-err']}>
                  {buildResult.success ? 'SUCCESS' : 'FAILED'}
                </span>
                <span class="muted tabular" style="margin-left: 8px;">{buildResult.duration}</span>
              </div>
              {#if buildResult.outputDir}
                <button onclick={() => openOutFolder(buildResult!.outputDir)}>{t.openFolder}</button>
              {/if}
            </div>
            {#if buildResult.error}
              <div class="err-banner selectable">{buildResult.error}</div>
            {/if}
            {#if buildResult.artifacts?.length}
              <div class="label-sm">{t.artifactsTitle}</div>
              {#each buildResult.artifacts as art}
                <div class="art-row">
                  <span class="mono selectable">{art.name}</span>
                  <span class="muted tabular">{formatBytes(art.size)}</span>
                </div>
              {/each}
            {/if}
          </div>
        {/if}
      </section>
    {/if}
    </main>
  </div>

  <!-- Collapsible Log Drawer -->
  {#if showLogDrawer}
    <section class="log-drawer">
      <div class="log-header">
        <span class="label-sm">{t.logsTitle} (<span class="tabular">{logs.length}</span>)</span>
        <button class="mini-btn" onclick={() => (logs = [])}>{t.clearLogs}</button>
      </div>
      <div class="log-body selectable" bind:this={logEl}>
        {#each logs as entry}
          <div class={['log-line', `level-${entry.level}`]}>
            <span class="log-time tabular">{entry.time}</span>
            <span class="log-src">[{entry.source}]</span>
            <span class="log-msg">{entry.message}</span>
          </div>
        {/each}
      </div>
    </section>
  {/if}

  <!-- Bottom 1-line Status Bar (30px, #181818) -->
  <footer class="status-bar">
    <div class="status-left">
      <span class={['dot', isBuilding ? 'dot-warn' : toolchain?.allReady ? 'dot-ok' : 'dot-err']}></span>
      <span>{isBuilding ? t.building : toolchain?.allReady ? t.ready : t.missing}</span>
      {#if repoStatus?.commitHash}
        <span class="sep">·</span>
        <span class="mono">{repoStatus.commitHash}</span>
      {/if}
      {#if patchReport}
        <span class="sep">·</span>
        <span class="tabular">{patchReport.summary}</span>
      {/if}
    </div>
    <div class="status-right">
      <button class="status-toggle tabular" onclick={() => (showLogDrawer = !showLogDrawer)}>
        {t.logsTitle} ({logs.length}) {showLogDrawer ? '▾' : '▴'}
      </button>
    </div>
  </footer>
</div>

<style>
  .shell {
    display: flex;
    flex-direction: column;
    height: 100vh;
    width: 100vw;
    background: var(--bg-app);
  }

  /* Top Bar — Adobe Spectrum Dark 48px */
  .top-bar {
    height: var(--topbar-h);
    padding: 0 12px 0 88px;
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    background: var(--bg-titlebar);
    border-bottom: 1px solid var(--border-subtle);
    flex-shrink: 0;
  }

  .brand-area {
    display: flex;
    align-items: center;
    min-width: 0;
  }

  .brand-title {
    font-weight: 700;
    font-size: 13.5px;
    letter-spacing: -0.01em;
    color: var(--text-primary);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  /* Workspace + Left Step Sidebar */
  .workspace {
    flex: 1;
    display: flex;
    min-height: 0;
  }

  .sidebar {
    width: 186px;
    background: var(--bg-panel);
    border-right: 1px solid var(--border-subtle);
    padding: 10px 8px;
    display: flex;
    flex-direction: column;
    gap: 4px;
    flex-shrink: 0;
  }

  .nav-item {
    display: flex;
    align-items: center;
    gap: 8px;
    text-align: left;
    padding: 8px 10px;
    font-size: 12.5px;
    font-weight: 600;
    border-radius: var(--radius-md);
    border: 1px solid transparent;
    background: transparent;
    color: var(--text-secondary);
  }

  .nav-item:hover {
    background: var(--bg-hover);
    border-color: transparent;
    color: var(--text-primary);
  }

  .nav-item.active {
    background: var(--accent-subtle);
    border-color: var(--accent);
    color: var(--text-primary);
  }

  .top-actions {
    display: flex;
    align-items: center;
    gap: 8px;
    flex-shrink: 0;
  }

  .os-pill {
    font-family: var(--mono);
    font-size: 11.5px;
    font-weight: 600;
    padding: 3px 8px;
    border-radius: var(--radius-sm);
    background: var(--bg-panel);
    border: 1px solid var(--border-subtle);
    color: var(--text-secondary);
  }

  .ghost-btn {
    padding: 4px 9px;
    font-size: 12px;
    background: transparent;
    border-color: var(--border-subtle);
    color: var(--text-secondary);
  }

  .ghost-btn:hover:not(:disabled) {
    background: var(--bg-hover);
    color: var(--text-primary);
  }

  .dot {
    width: 7px;
    height: 7px;
    border-radius: var(--radius-pill);
    background: var(--text-muted);
    flex-shrink: 0;
  }

  .dot-ok { background: var(--success); }
  .dot-warn { background: var(--warning); }
  .dot-err { background: var(--error); }

  /* Views Container */
  .views-container {
    flex: 1;
    min-height: 0;
    padding: 10px 12px;
    display: flex;
    flex-direction: column;
    overflow: hidden;
  }

  .scroll-view {
    flex: 1;
    overflow-y: auto;
    padding-right: 2px;
  }

  .panel {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }

  .panel-fill {
    flex: 1;
    min-height: 0;
  }

  .panel-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
  }

  .panel-header h2 {
    font-size: 16px;
    font-weight: 700;
    letter-spacing: -0.015em;
  }

  .btn-row {
    display: flex;
    gap: 6px;
    flex-wrap: wrap;
  }

  .card {
    background: var(--bg-panel);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-lg);
    padding: 12px 14px;
  }

  .form-stack {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }

  .form-grid {
    display: grid;
    grid-template-columns: 1fr 220px;
    gap: 10px;
  }

  label {
    display: flex;
    flex-direction: column;
    gap: 5px;
    font-size: 12px;
    font-weight: 600;
    color: var(--text-secondary);
  }

  .check-list {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .check-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding-bottom: 8px;
    border-bottom: 1px solid var(--border-subtle);
  }

  .check-row:last-child {
    border-bottom: none;
    padding-bottom: 0;
  }

  .check-left {
    display: flex;
    align-items: center;
    gap: 10px;
  }

  .check-name {
    font-weight: 600;
    color: var(--text-primary);
  }

  .check-meta {
    font-size: 12px;
    color: var(--text-secondary);
    font-family: var(--mono);
  }

  .tag {
    font-size: 10.5px;
    padding: 1px 5px;
    border-radius: var(--radius-sm);
    background: var(--bg-panel-elevated);
    border: 1px solid var(--border-subtle);
    color: var(--text-secondary);
    margin-left: 6px;
    font-weight: 500;
  }

  .badge {
    display: inline-block;
    font-size: 10.5px;
    font-weight: 700;
    padding: 2px 6px;
    border-radius: var(--radius-sm);
    font-family: var(--mono);
    text-transform: uppercase;
  }

  .badge-ok { background: rgba(45, 157, 120, 0.18); color: #54C59F; border: 1px solid rgba(45, 157, 120, 0.5); }
  .badge-warn { background: rgba(230, 134, 25, 0.18); color: #F5A64B; border: 1px solid rgba(230, 134, 25, 0.5); }
  .badge-info { background: var(--accent-subtle); color: #6EB0F7; border: 1px solid rgba(38, 128, 235, 0.45); }
  .badge-err { background: rgba(227, 72, 80, 0.18); color: #F28B90; border: 1px solid rgba(227, 72, 80, 0.5); }
  .badge-muted { background: var(--bg-panel-elevated); color: var(--text-secondary); border: 1px solid var(--border-subtle); }

  .label-sm {
    font-size: 11.5px;
    font-weight: 600;
    color: var(--text-secondary);
    text-transform: uppercase;
    letter-spacing: 0.03em;
  }

  .code-line {
    margin-top: 6px;
    padding: 8px 10px;
    border-radius: var(--radius-md);
    background: var(--bg-control);
    border: 1px solid var(--border-subtle);
    font-family: var(--mono);
    font-size: 12px;
    overflow-x: auto;
    color: var(--text-primary);
  }

  .kv-grid {
    display: grid;
    grid-template-columns: repeat(2, 1fr);
    gap: 10px;
  }

  .kv-grid .k {
    display: block;
    font-size: 11.5px;
    color: var(--text-secondary);
  }

  .kv-grid .v {
    font-weight: 600;
    color: var(--text-primary);
  }

  .commit-msg {
    margin-top: 10px;
    padding-top: 10px;
    border-top: 1px solid var(--border-subtle);
    font-size: 12.5px;
  }

  .info-banner {
    margin-top: 6px;
    padding: 7px 10px;
    border-radius: var(--radius-md);
    background: var(--accent-subtle);
    border: 1px solid rgba(38, 128, 235, 0.45);
    color: #C4DFFA;
    font-size: 12px;
  }

  .err-banner {
    padding: 8px 10px;
    border-radius: var(--radius-md);
    background: rgba(227, 72, 80, 0.14);
    border: 1px solid rgba(227, 72, 80, 0.5);
    color: #F6B3B7;
    font-size: 12.5px;
  }

  .options-box {
    display: flex;
    flex-direction: column;
    gap: 8px;
  }

  .opt-row {
    display: flex;
    align-items: center;
    gap: 16px;
    flex-wrap: wrap;
  }

  .opt-col {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }

  .chk {
    flex-direction: row;
    align-items: center;
    gap: 6px;
    color: var(--text-primary);
    font-size: 13px;
    font-weight: 500;
    cursor: pointer;
  }

  .chk-card {
    flex-direction: row;
    align-items: flex-start;
    gap: 10px;
    padding: 8px 10px;
    border-radius: var(--radius-md);
    background: var(--bg-panel-elevated);
    border: 1px solid var(--border-subtle);
    cursor: pointer;
  }

  .chk-card:hover {
    background: var(--bg-hover);
  }

  .chk-title {
    font-weight: 600;
    color: var(--text-primary);
    font-size: 13px;
  }

  .chk-desc {
    font-size: 11.5px;
    font-weight: 400;
    color: var(--text-secondary);
  }

  .diff-split {
    flex: 1;
    min-height: 180px;
    display: grid;
    grid-template-columns: 270px 1fr;
    gap: 8px;
    overflow: hidden;
  }

  .file-list {
    background: var(--bg-panel);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-lg);
    padding: 6px;
    overflow-y: auto;
    display: flex;
    flex-direction: column;
    gap: 4px;
  }

  .file-item {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 4px;
    padding: 7px 8px;
    background: transparent;
    border-color: transparent;
    border-radius: var(--radius-md);
    text-align: left;
  }

  .file-item:hover {
    background: var(--bg-hover);
  }

  .file-item.selected {
    background: var(--accent-subtle);
    border-color: var(--accent);
  }

  .file-path {
    font-family: var(--mono);
    font-size: 11.5px;
    font-weight: 500;
    word-break: break-all;
  }

  .diff-pane {
    background: var(--bg-control);
    border: 1px solid var(--border-subtle);
    border-radius: var(--radius-lg);
    display: flex;
    flex-direction: column;
    overflow: hidden;
  }

  .rules-strip {
    padding: 7px 10px;
    background: var(--bg-panel);
    border-bottom: 1px solid var(--border-subtle);
    display: flex;
    flex-direction: column;
    gap: 4px;
    font-size: 12px;
  }

  .rule-line {
    display: flex;
    align-items: center;
    gap: 7px;
    flex-wrap: wrap;
  }

  .diff-code {
    flex: 1;
    overflow: auto;
    padding: 10px;
    font-family: var(--mono);
    font-size: 12px;
    line-height: 1.5;
  }

  .diff-add { color: #7EE0BC; background: rgba(45, 157, 120, 0.16); display: block; }
  .diff-del { color: #F59EA3; background: rgba(227, 72, 80, 0.16); display: block; }
  .diff-hunk { color: #6EB0F7; font-weight: 600; display: block; }

  .art-row {
    display: flex;
    justify-content: space-between;
    padding: 6px 0;
    border-bottom: 1px solid var(--border-subtle);
  }

  .art-row:last-child { border-bottom: none; }

  .empty-msg {
    color: var(--text-secondary);
    padding: 16px;
    text-align: center;
  }

  .mono { font-family: var(--mono); }
  .muted { color: var(--text-secondary); }

  /* Log Drawer */
  .log-drawer {
    height: 144px;
    background: var(--bg-control);
    border-top: 1px solid var(--border-subtle);
    display: flex;
    flex-direction: column;
    flex-shrink: 0;
  }

  .log-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 4px 12px;
    background: var(--bg-panel-elevated);
    border-bottom: 1px solid var(--border-subtle);
  }

  .mini-btn {
    padding: 2px 7px;
    font-size: 11px;
  }

  .log-body {
    flex: 1;
    overflow-y: auto;
    padding: 6px 12px;
    font-family: var(--mono);
    font-size: 11.5px;
  }

  .log-line {
    white-space: pre-wrap;
    word-break: break-word;
    margin-bottom: 2px;
  }

  .log-time { color: var(--text-muted); margin-right: 6px; }
  .log-src { color: var(--text-secondary); margin-right: 6px; }
  .level-success .log-msg { color: #54C59F; }
  .level-warn .log-msg { color: #F5A64B; }
  .level-error .log-msg { color: #F28B90; }

  /* Bottom Status Bar — 30px, #181818 */
  .status-bar {
    height: var(--statusbar-h);
    padding: 0 12px;
    background: var(--bg-titlebar);
    border-top: 1px solid var(--border-subtle);
    display: flex;
    align-items: center;
    justify-content: space-between;
    font-size: 12px;
    color: var(--text-secondary);
    flex-shrink: 0;
  }

  .status-left {
    display: flex;
    align-items: center;
    gap: 7px;
    min-width: 0;
    overflow: hidden;
    white-space: nowrap;
  }

  .sep { color: var(--text-muted); }

  .status-toggle {
    padding: 2px 8px;
    font-size: 11.5px;
    background: transparent;
    border-color: transparent;
    color: var(--text-secondary);
  }

  .status-toggle:hover {
    background: var(--bg-hover);
    color: var(--text-primary);
  }

  @media (max-width: 960px) {
    .sidebar {
      width: 152px;
    }
    .form-grid {
      grid-template-columns: 1fr;
    }
    .diff-split {
      grid-template-columns: 1fr;
      grid-template-rows: 140px 1fr;
    }
  }
</style>
