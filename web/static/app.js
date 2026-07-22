'use strict';

const state = {
  about: null,
  jobs: [],
  matches: [],
  players: [],
  activeView: 'dashboard',
};

const elements = {
  status: document.querySelector('#system-status'),
  engineVersion: document.querySelector('#engine-version'),
  fileInput: document.querySelector('#demo-file'),
  dropZone: document.querySelector('#drop-zone'),
  uploadFeedback: document.querySelector('#upload-feedback'),
  uploadLimit: document.querySelector('#upload-limit'),
  jobsList: document.querySelector('#jobs-list'),
  recentMatches: document.querySelector('#recent-matches'),
  matchesList: document.querySelector('#matches-list'),
  playersList: document.querySelector('#players-list'),
  playerSearch: document.querySelector('#player-search'),
  aboutContent: document.querySelector('#about-content'),
  metricMatches: document.querySelector('#metric-matches'),
  metricPlayers: document.querySelector('#metric-players'),
  metricActive: document.querySelector('#metric-active'),
  overviewDetails: document.querySelector('#overview-details'),
  dialog: document.querySelector('#detail-dialog'),
  dialogTitle: document.querySelector('#dialog-title'),
  dialogContent: document.querySelector('#dialog-content'),
};

window.addEventListener('DOMContentLoaded', initialize);

async function initialize() {
  bindEvents();
  await Promise.allSettled([loadAbout(), refreshHealth(), refreshJobs(), refreshMatches(), refreshPlayers()]);
  window.setInterval(poll, 2500);
}

function bindEvents() {
  document.querySelectorAll('[data-view]').forEach((button) => {
    button.addEventListener('click', () => switchView(button.dataset.view));
  });
  document.querySelectorAll('[data-switch-view]').forEach((button) => {
    button.addEventListener('click', () => switchView(button.dataset.switchView));
  });
  document.querySelector('#refresh-jobs').addEventListener('click', refreshJobs);
  document.querySelector('#refresh-matches').addEventListener('click', async () => {
    await refreshMatches();
    await refreshPlayers();
  });
  document.querySelector('#dialog-close').addEventListener('click', () => elements.dialog.close());
  elements.dialog.addEventListener('click', (event) => {
    if (event.target === elements.dialog) elements.dialog.close();
  });
  elements.fileInput.addEventListener('change', () => {
    const [file] = elements.fileInput.files;
    if (file) uploadFile(file);
  });
  ['dragenter', 'dragover'].forEach((eventName) => {
    elements.dropZone.addEventListener(eventName, (event) => {
      event.preventDefault();
      elements.dropZone.classList.add('dragging');
    });
  });
  ['dragleave', 'drop'].forEach((eventName) => {
    elements.dropZone.addEventListener(eventName, (event) => {
      event.preventDefault();
      elements.dropZone.classList.remove('dragging');
    });
  });
  elements.dropZone.addEventListener('drop', (event) => {
    const [file] = event.dataTransfer.files;
    if (file) uploadFile(file);
  });
  elements.recentMatches.addEventListener('click', matchCardClick);
  elements.matchesList.addEventListener('click', matchCardClick);
  elements.playersList.addEventListener('click', playerRowClick);
  let searchTimer;
  elements.playerSearch.addEventListener('input', () => {
    window.clearTimeout(searchTimer);
    searchTimer = window.setTimeout(() => refreshPlayers(elements.playerSearch.value.trim()), 250);
  });
}

async function poll() {
  const hasActiveJobs = state.jobs.some((job) => job.status === 'queued' || job.status === 'running');
  await refreshHealth();
  if (hasActiveJobs) {
    const previousCompleted = new Set(state.jobs.filter((job) => job.status === 'completed').map((job) => job.id));
    await refreshJobs();
    const newlyCompleted = state.jobs.some((job) => job.status === 'completed' && !previousCompleted.has(job.id));
    if (newlyCompleted) {
      await refreshMatches();
      await refreshPlayers();
    }
  }
}

function switchView(view) {
  const viewChanged = state.activeView !== view;
  state.activeView = view;
  document.querySelectorAll('.tab').forEach((button) => {
    const active = button.dataset.view === view;
    button.classList.toggle('active', active);
    if (active) button.setAttribute('aria-current', 'page');
    else button.removeAttribute('aria-current');
  });
  document.querySelectorAll('.view').forEach((section) => section.classList.toggle('active', section.id === `view-${view}`));
  const activeTab = document.querySelector(`.tab[data-view="${view}"]`);
  document.title = view === 'dashboard' ? 'CS2 Demo Reviewer' : `${activeTab?.textContent.trim() || 'CS2 Demo Reviewer'} · CS2 Demo Reviewer`;
  if (viewChanged) window.scrollTo(0, 0);
}

async function api(path, options = {}) {
  const response = await fetch(path, options);
  if (response.status === 204) return null;
  let payload;
  try {
    payload = await response.json();
  } catch {
    payload = null;
  }
  if (!response.ok) {
    const message = payload?.error?.message || `${response.status} ${response.statusText}`;
    throw new Error(message);
  }
  return payload;
}

async function refreshHealth() {
  try {
    const health = await api('/api/health');
    const active = Number(health.activeWorkers) + Number(health.queueDepth);
    elements.status.textContent = active ? `Online · ${active} active` : 'Online';
    elements.status.className = 'system-status online';
    elements.metricActive.textContent = String(active).padStart(2, '0');
  } catch {
    elements.status.textContent = 'Offline';
    elements.status.className = 'system-status offline';
  }
}

async function loadAbout() {
  try {
    state.about = await api('/api/v1/about');
    const megabytes = Math.round(state.about.maxUploadBytes / 1024 / 1024);
    elements.uploadLimit.textContent = `${megabytes} MB max`;
    elements.engineVersion.textContent = state.about.analyzerVersion;
    renderAbout();
    renderOverview();
  } catch (error) {
    elements.engineVersion.textContent = 'Unavailable';
    elements.aboutContent.innerHTML = `<p class="eyebrow">Configuration error</p><h2>About information unavailable</h2><p class="muted">${escapeHTML(error.message)}</p>`;
  }
}

async function refreshJobs() {
  try {
    const payload = await api('/api/v1/jobs?limit=30');
    state.jobs = payload.jobs || [];
    renderJobs();
    renderOverview();
  } catch (error) {
    elements.jobsList.className = 'stack empty-state';
    elements.jobsList.textContent = error.message;
  }
}

async function refreshMatches() {
  try {
    const payload = await api('/api/v1/matches?limit=200');
    state.matches = payload.matches || [];
    renderMatches();
    renderOverview();
  } catch (error) {
    elements.matchesList.className = 'card-grid empty-state';
    elements.matchesList.textContent = error.message;
  }
}

async function refreshPlayers(query = '') {
  try {
    const suffix = query ? `?limit=500&q=${encodeURIComponent(query)}` : '?limit=500';
    const payload = await api(`/api/v1/players${suffix}`);
    state.players = payload.players || [];
    renderPlayers();
    renderOverview();
  } catch (error) {
    elements.playersList.className = 'table-wrap empty-state';
    elements.playersList.textContent = error.message;
  }
}

async function uploadFile(file) {
  const lowerName = file.name.toLowerCase();
  if (!lowerName.endsWith('.dem') && !lowerName.endsWith('.dem.bz2')) {
    setUploadFeedback('Choose a file ending in .dem or .dem.bz2.', 'error');
    return;
  }
  if (state.about && file.size > state.about.maxUploadBytes) {
    setUploadFeedback(`The selected file is larger than ${formatBytes(state.about.maxUploadBytes)}.`, 'error');
    return;
  }

  setUploadFeedback(`Copying ${file.name} into the local analysis queue…`, '');
  elements.fileInput.disabled = true;
  const form = new FormData();
  form.append('demo', file, file.name);
  try {
    const payload = await api('/api/v1/demos', { method: 'POST', body: form });
    setUploadFeedback(`Queued ${payload.job.originalName}. You can leave this tab open while it is analyzed.`, 'success');
    elements.fileInput.value = '';
    await refreshJobs();
  } catch (error) {
    setUploadFeedback(error.message, 'error');
  } finally {
    elements.fileInput.disabled = false;
  }
}

function setUploadFeedback(message, className) {
  elements.uploadFeedback.textContent = message;
  elements.uploadFeedback.className = `upload-feedback ${className}`.trim();
}

function renderJobs() {
  if (!state.jobs.length) {
    elements.jobsList.className = 'stack empty-state';
    elements.jobsList.innerHTML = emptyState('—', 'No jobs in the queue', 'Choose a demo above to start an analysis.');
    return;
  }
  elements.jobsList.className = 'stack';
  elements.jobsList.innerHTML = state.jobs.map((job) => {
    const progress = Math.max(0, Math.min(100, Math.round((job.progress || 0) * 100)));
    const subtitle = job.error
      ? `<span>${escapeHTML(job.error)}</span>`
      : `<span>${escapeHTML(job.source)} · ${formatDate(job.createdAt)}</span>`;
    const resultLink = job.matchId
      ? `<button class="link-button small" data-open-match="${escapeAttribute(job.matchId)}" type="button">Open report</button>`
      : '';
    return `
      <article class="job-row">
        <div class="job-file-mark">DEM</div>
        <div class="job-meta">
          <div class="job-title">
            <span class="status ${escapeAttribute(job.status)}">${escapeHTML(job.status)}</span>
            <strong title="${escapeAttribute(job.originalName)}">${escapeHTML(job.originalName)}</strong>
          </div>
          <div class="job-subtitle">${subtitle}</div>
        </div>
        <div class="job-progress">
          <progress max="100" value="${progress}">${progress}%</progress>
          <div class="progress-readout"><span>${progress}%</span>${resultLink}</div>
        </div>
      </article>`;
  }).join('');
  elements.jobsList.querySelectorAll('[data-open-match]').forEach((button) => {
    button.addEventListener('click', () => openMatch(button.dataset.openMatch));
  });
}

function renderMatches() {
  const html = state.matches.map(matchCard).join('');
  if (!html) {
    elements.matchesList.className = 'card-grid empty-state';
    elements.matchesList.innerHTML = emptyState('—', 'No analyzed demos', 'Completed match reports will appear here.');
    elements.recentMatches.className = 'card-grid empty-state';
    elements.recentMatches.innerHTML = emptyState('—', 'No reports yet', 'Analyze a CS2 demo to create your first report.');
    return;
  }
  elements.matchesList.className = 'card-grid';
  elements.matchesList.innerHTML = html;
  elements.recentMatches.className = 'card-grid';
  elements.recentMatches.innerHTML = state.matches.slice(0, 6).map(matchCard).join('');
}

function matchCard(match) {
  const mapName = match.mapName || 'Unknown map';
  return `
    <article class="match-card">
      <button type="button" data-match-id="${escapeAttribute(match.id)}">
        <div class="match-card-main">
          <div>
            <div class="card-title">${escapeHTML(mapName)}</div>
            <div class="card-file">${escapeHTML(match.fileName)}</div>
          </div>
        </div>
        <div class="match-card-date"><span>Analyzed</span><strong>${escapeHTML(formatDateShort(match.analyzedAt))}</strong></div>
        <div class="match-stats"><span>${match.rounds} rounds</span><span>${match.playerCount} players</span><span>${formatDuration(match.durationSeconds)}</span></div>
        <div class="match-signal"><span>Signal</span><strong>${escapeHTML(match.highestLabel)}</strong></div>
        <div class="match-score"><span>Priority</span>${scoreBadge(match.highestScore, 'Highest player score')}</div>
        <span class="row-arrow" aria-hidden="true">→</span>
      </button>
    </article>`;
}

function matchCardClick(event) {
  const button = event.target.closest('[data-match-id]');
  if (button) openMatch(button.dataset.matchId);
}

function renderPlayers() {
  if (!state.players.length) {
    elements.playersList.className = 'table-wrap empty-state';
    const searching = Boolean(elements.playerSearch.value.trim());
    elements.playersList.innerHTML = emptyState(searching ? '×' : '—', searching ? 'No matching players' : 'No player profiles', searching ? 'Try a different name or Steam ID.' : 'Player profiles appear after the first demo is analyzed.');
    return;
  }
  elements.playersList.className = 'table-wrap';
  elements.playersList.innerHTML = `
    <table>
      <thead><tr><th>Player</th><th class="numeric">Matches</th><th class="numeric">Review priority</th><th class="numeric">Highest</th><th>Latest</th></tr></thead>
      <tbody>
        ${state.players.map((player) => `
          <tr data-action="player" data-player-id="${escapeAttribute(player.steamId)}">
            <td><div class="player-cell"><span><span class="player-name">${escapeHTML(player.name)}</span><span class="subtle-id">${escapeHTML(player.steamId)}</span></span></div></td>
            <td class="numeric">${String(player.matches).padStart(2, '0')}</td>
            <td class="numeric">${scoreBadge(player.aggregatePriority ?? player.highestScore)}</td>
            <td class="numeric">${player.highestScore}</td>
            <td>${formatDate(player.latestAt)}<span class="subtle-id">Score ${player.latestScore}</span></td>
          </tr>`).join('')}
      </tbody>
    </table>`;
}

function playerRowClick(event) {
  const row = event.target.closest('[data-player-id]');
  if (row) openPlayer(row.dataset.playerId);
}

function renderOverview() {
  const active = state.jobs.filter((job) => job.status === 'queued' || job.status === 'running').length;
  elements.metricMatches.textContent = String(state.matches.length).padStart(2, '0');
  elements.metricPlayers.textContent = String(state.players.length).padStart(2, '0');
  elements.metricActive.textContent = String(active).padStart(2, '0');
  const watch = state.about?.watchFolderEnabled ? 'Enabled' : 'Off';
  const retention = state.about?.keepDemos ? 'Keep files' : 'Delete after analysis';
  elements.overviewDetails.innerHTML = `
    <div class="overview-row"><span>Watch folder</span><strong>${watch}</strong></div>
    <div class="overview-row"><span>Raw demos</span><strong>${retention}</strong></div>
    <div class="overview-row"><span>Rules</span><strong>${escapeHTML(state.about?.rulesVersion || 'Loading')}</strong></div>
	<div class="overview-row"><span>Map geometry</span><strong>${state.about?.geometryConfigured ? 'Configured' : 'Fallback mode'}</strong></div>
    <div class="overview-row"><span>Ranking model</span><strong>${escapeHTML(state.about?.modelVersion || 'Not configured')}</strong></div>`;
}

function renderAbout() {
  if (!state.about) return;
  elements.aboutContent.innerHTML = `
    <div class="about-intro">
      <p class="eyebrow">About this build</p>
      <h2>Explainable replay review</h2>
      <p class="about-lead">${escapeHTML(state.about.application)} turns CS2 demo telemetry into signals and timestamps for manual review. It cannot inspect a player's computer or prove that cheat software was present.</p>
    </div>
    <div class="report-meta">
      <div class="meta-box"><small>Analyzer</small><strong>${escapeHTML(state.about.analyzerVersion)}</strong></div>
      <div class="meta-box"><small>Rules</small><strong>${escapeHTML(state.about.rulesVersion)}</strong></div>
      <div class="meta-box"><small>Ranking model</small><strong>${escapeHTML(state.about.modelVersion || 'Not configured')}</strong></div>
      <div class="meta-box"><small>Upload limit</small><strong>${formatBytes(state.about.maxUploadBytes)}</strong></div>
      <div class="meta-box"><small>Watch folder</small><strong>${state.about.watchFolderEnabled ? 'Enabled' : 'Off'}</strong></div>
	  <div class="meta-box"><small>Map geometry</small><strong>${state.about.geometryConfigured ? 'Configured' : 'Fallback mode'}</strong></div>
      <div class="meta-box"><small>Raw demos</small><strong>${state.about.keepDemos ? 'Kept' : 'Deleted after analysis'}</strong></div>
    </div>
    <div class="doctrine-list">
      <article><h3>Review priority</h3><p>A 0–100 triage index led by the strongest behavior family. It is not proof of cheating.</p></article>
      <article><h3>Detector reliability</h3><p>Measurement coverage is separate from anomaly strength; unavailable evidence is never treated as normal.</p></article>
      <article><h3>Evidence timestamps</h3><p>Round, tick, and replay times for checking individual moments in the demo.</p></article>
    </div>
    <h3>Current signal coverage</h3>
    <ul class="coverage-list">
      <li>Victim-linked aim</li><li>View-direction mismatch</li><li>Spin / extreme view</li><li>Target switching</li><li>Weapon outcomes</li><li>Jump timing</li><li>Smoke volumes</li><li>Optional map geometry</li>
    </ul>
    <section class="notice doctrine-notice"><strong>Limitations:</strong> exact line of sight, voice communications, sound cues, client processes, and cheat signatures are outside this replay-only analysis. ${escapeHTML(state.about.notice)}</section>`;
}

async function openMatch(matchId) {
  openDialogLoading('Match report');
  try {
    const payload = await api(`/api/v1/matches/${encodeURIComponent(matchId)}`);
    renderMatchDialog(payload.match);
  } catch (error) {
    renderDialogError(error);
  }
}

function renderMatchDialog(match) {
  elements.dialogTitle.innerHTML = `<p class="eyebrow">Match report</p><h2>${escapeHTML(match.mapName || 'Unknown map')}</h2><span class="subtle-id">${escapeHTML(match.fileName)}</span>`;
  elements.dialogContent.innerHTML = `
    <div class="report-command-bar">
      <div class="report-identity"><span>Report ID</span><code>${escapeHTML(match.id)}</code></div>
      <button class="danger small" id="delete-match" type="button">Delete report</button>
    </div>
    <section class="notice"><strong>Review signal only.</strong> ${escapeHTML(match.importantNotice)}</section>
    <div class="report-meta">
      <div class="meta-box"><small>Analyzed</small><strong>${formatDate(match.analyzedAt)}</strong></div>
      <div class="meta-box"><small>Rounds</small><strong>${match.rounds}</strong></div>
      <div class="meta-box"><small>Duration</small><strong>${formatDuration(match.durationSeconds)}</strong></div>
      <div class="meta-box"><small>Tick rate</small><strong>${Number(match.tickRate || 0).toFixed(1)} Hz</strong></div>
      <div class="meta-box"><small>Players</small><strong>${match.players.length}</strong></div>
      <div class="meta-box"><small>Rules</small><strong>${escapeHTML(match.rulesVersion)}</strong></div>
      <div class="meta-box"><small>Visibility</small><strong>${escapeHTML(match.visibility?.status || 'legacy')}</strong></div>
	  <div class="meta-box"><small>Visibility source</small><strong>${escapeHTML(match.visibility?.source || 'legacy report')}</strong></div>
	  <div class="meta-box"><small>Geometry version</small><strong>${escapeHTML(match.visibility?.geometryVersion || 'none')}</strong></div>
    </div>
    <div class="file-proof"><span>SHA-256</span><code>${escapeHTML(match.fileSha256)}</code></div>
	${match.visibility?.limitations ? `<section class="notice"><strong>Visibility limit.</strong> ${escapeHTML(match.visibility.limitations)}</section>` : ''}
    <div class="section-label">Player scores</div>
    ${renderPlayerSummaryTable(match.players)}
    <div class="section-label">Detector details and evidence</div>
    <section aria-label="Player detector details">
      ${match.players.map(renderPlayerReport).join('')}
    </section>
    ${match.parserWarnings?.length ? `<section class="player-report"><h3>Parser warnings</h3><ul class="muted">${match.parserWarnings.map((warning) => `<li>${escapeHTML(warning)}</li>`).join('')}</ul></section>` : ''}`;

  document.querySelector('#delete-match').addEventListener('click', async () => {
    const confirmed = window.confirm('Delete this local report? The original demo cannot be restored unless KEEP_DEMOS was enabled.');
    if (!confirmed) return;
    try {
      await api(`/api/v1/matches/${encodeURIComponent(match.id)}`, { method: 'DELETE' });
      elements.dialog.close();
      await refreshMatches();
      await refreshPlayers();
    } catch (error) {
      window.alert(error.message);
    }
  });
  elements.dialogContent.querySelectorAll('[data-profile-id]').forEach((button) => {
    button.addEventListener('click', () => openPlayer(button.dataset.profileId));
  });
}

function renderPlayerSummaryTable(players) {
  return `
    <div class="table-wrap player-report">
      <table>
        <thead><tr><th>Player</th><th>Last side</th><th class="numeric">Priority</th><th>Coverage</th><th>K / D</th><th>Label</th></tr></thead>
        <tbody>
          ${players.map((player) => `
            <tr>
              <td><div class="player-cell"><span><button class="link-button player-name" type="button" ${player.steamId ? `data-profile-id="${escapeAttribute(player.steamId)}"` : 'disabled'}>${escapeHTML(player.name)}</button><span class="subtle-id">${player.isBot ? 'BOT' : escapeHTML(player.steamId || 'NO STEAM ID')}</span></span></div></td>
              <td>${escapeHTML(player.lastSide)}</td>
			  <td class="numeric">${scoreBadge(player.reviewPriority ?? player.overallScore)}</td>
              <td>${player.coverage == null ? escapeHTML(player.confidence) : `${player.coverage}% · ${escapeHTML(player.confidence)}`}</td>
              <td>${player.stats.kills} / ${player.stats.deaths}</td>
              <td>${escapeHTML(player.label)}</td>
            </tr>`).join('')}
        </tbody>
      </table>
    </div>`;
}

function renderPlayerReport(player) {
  const evidence = player.evidence || [];
  const detectors = player.detectors?.length
    ? player.detectors
    : (player.diagnostics || []).map((item, index) => ({ id: `legacy-${index}`, name: item.name, score: item.score, reliability: 0, status: 'legacy', opportunities: item.sampleSize, explanation: item.summary, limitations: item.limitations }));
  const features = player.features || {};
  const aim = features.aim || {};
  const view = features.view || {};
  const visibility = features.visibility || {};
  const coverage = features.coverage || {};
  return `
    <details class="player-report">
      <summary class="player-heading">
        <span class="player-summary-copy"><strong>${escapeHTML(player.name)}</strong><small>${escapeHTML(player.label)} · ${escapeHTML(player.confidence)} sample confidence</small></span>
		${scoreBadge(player.reviewPriority ?? player.overallScore)}
      </summary>
      ${renderFamilyScores(player.familyScores)}
      ${player.model?.status === 'calibrated' ? `<section class="model-readout"><strong>${escapeHTML(player.model.version)}</strong><span>Calibrated rank ${player.model.calibratedScore}/100 · raw ${player.model.rawScore}/100 · threshold ${Math.round(player.model.decisionThreshold * 100)}/100</span><small>${escapeHTML(player.model.notice)}</small></section>` : ''}
      <div class="detector-grid">${detectors.map(renderDetector).join('')}</div>
      <div class="report-meta">
        <div class="meta-box"><small>Shots / hit events</small><strong>${player.stats.shots} / ${player.stats.hits}</strong></div>
        <div class="meta-box"><small>Kills / headshots</small><strong>${player.stats.kills} / ${player.stats.headshots}</strong></div>
        <div class="meta-box"><small>Victim-linked shots</small><strong>${player.stats.linkedShots || 0} / ${player.stats.shots}</strong></div>
        <div class="meta-box"><small>View mismatches</small><strong>${aim.victimLinkedViewMismatches || 0} / ${aim.victimLinkedSamples || 0}</strong></div>
        <div class="meta-box"><small>Extreme-pitch frames</small><strong>${view.extremePitchSamples || 0} / ${view.samples || 0}</strong></div>
        <div class="meta-box"><small>Spin windows</small><strong>${view.sustainedSpinWindows || 0}</strong></div>
        <div class="meta-box"><small>Wall / smoke / no-scope</small><strong>${player.stats.wallbangKills} / ${player.stats.throughSmokeKills} / ${player.stats.noScopeSniperKills || 0}</strong></div>
		<div class="meta-box"><small>Geometry occluded / traced</small><strong>${visibility.geometryOccludedShots || 0} / ${visibility.geometryTracedShots || 0}</strong></div>
		<div class="meta-box"><small>Smoke rays / penetration</small><strong>${visibility.smokeRayIntersections || 0} / ${visibility.penetratingShots || 0}</strong></div>
        <div class="meta-box"><small>Perfect jump timings</small><strong>${player.stats.perfectJumps} / ${player.stats.jumpOpportunities}</strong></div>
      </div>
      <div class="coverage-readout"><span>View frames ${coverage.validViewFrames || 0}</span><span>Target frames ${coverage.validTargetFrames || 0}</span><span>Linked ${coverage.shotsWithVictimContext || 0}</span><span>Unlinked ${coverage.unlinkedDamageEvents || 0}</span><span>Geometry traces ${coverage.geometryTraceAttempts || 0}</span></div>
      ${renderWeaponTable(features.weapons || [])}
	  ${renderRoundTable(features.rounds || [])}
      <h3>Evidence timestamps</h3>
      <div class="evidence-list">
        ${evidence.length ? evidence.map(renderEvidence).join('') : '<p class="muted">No individual evidence events were retained for this player.</p>'}
      </div>
    </details>`;
}

function renderDetector(detector) {
  const reliability = Math.max(0, Math.min(100, Number(detector.reliability) || 0));
  return `
    <article class="detector detector-${escapeAttribute(detector.status || 'unknown')}">
      <div class="detector-head"><strong>${escapeHTML(detector.name)}</strong><span>${detector.score}/100</span></div>
      <progress max="100" value="${detector.score}">${detector.score}</progress>
      <div class="detector-status"><span>${escapeHTML(detector.status || 'unknown')}</span><span>${reliability}% reliable</span><span>${detector.opportunities || 0} samples</span></div>
      <p>${escapeHTML(detector.explanation || detector.summary || '')}</p>
      ${detector.limitations ? `<p class="limitations"><strong>Limit:</strong> ${escapeHTML(detector.limitations)}</p>` : ''}
    </article>`;
}

function renderFamilyScores(families) {
  if (!families) return '';
  const entries = Object.entries(families).filter(([, value]) => Number.isFinite(Number(value)));
  return `<div class="family-strip">${entries.map(([name, value]) => `<span><small>${escapeHTML(humanize(name))}</small><strong>${Math.round(Number(value) || 0)}</strong></span>`).join('')}</div>`;
}

function renderWeaponTable(weapons) {
  if (!weapons.length) return '';
  return `
    <h3>Weapon context</h3>
    <div class="table-wrap compact-table"><table>
      <thead><tr><th>Weapon</th><th>Shots</th><th>Linked</th><th>Kills</th><th>HS</th><th>No-scope</th><th>Wall / smoke</th></tr></thead>
      <tbody>${weapons.map((weapon) => `<tr><td>${escapeHTML(weapon.name)}</td><td>${weapon.shots}</td><td>${weapon.linkedShots || 0}</td><td>${weapon.kills}</td><td>${weapon.headshots}</td><td>${weapon.noScopeKills || 0}</td><td>${weapon.wallbangKills || 0} / ${weapon.throughSmokeKills || 0}</td></tr>`).join('')}</tbody>
    </table></div>`;
}

function renderRoundTable(rounds) {
  if (!rounds.length) return '';
  return `
    <h3>Round context</h3>
    <div class="table-wrap compact-table"><table>
      <thead><tr><th>Round</th><th>Side</th><th>K / D</th><th>Shots / hits</th><th>Damage</th><th>Wall / smoke / no-scope</th><th>Max yaw</th></tr></thead>
      <tbody>${rounds.map((round) => `<tr><td>${round.round}</td><td>${escapeHTML(round.side || 'unknown')}</td><td>${round.kills} / ${round.deaths}</td><td>${round.shots} / ${round.hits}</td><td>${round.damage}</td><td>${round.wallbangKills || 0} / ${round.throughSmokeKills || 0} / ${round.noScopeKills || 0}</td><td>${Math.round(Number(round.maxYawSpeedDps) || 0)}°/s</td></tr>`).join('')}</tbody>
    </table></div>`;
}

function renderEvidence(item) {
  const metrics = Object.entries(item.metrics || {}).map(([key, value]) => `${escapeHTML(humanize(key))}: ${formatMetric(value)}`).join(' · ');
  return `
    <article class="evidence ${escapeAttribute(item.severity)}">
      <strong>${escapeHTML(humanize(item.kind))}</strong>
      <div>${escapeHTML(item.description)}</div>
      <small>Round ${item.round || '?'} · ${formatTimestamp(item.timeSeconds)} · tick ${item.tick}${metrics ? ` · ${metrics}` : ''}</small>
    </article>`;
}

async function openPlayer(steamId) {
  openDialogLoading('Player profile');
  try {
    const payload = await api(`/api/v1/players/${encodeURIComponent(steamId)}`);
    renderPlayerDialog(payload.player);
  } catch (error) {
    renderDialogError(error);
  }
}

function renderPlayerDialog(player) {
  elements.dialogTitle.innerHTML = `<p class="eyebrow">Player profile</p><h2>${escapeHTML(player.name)}</h2><span class="subtle-id">Steam ID ${escapeHTML(player.steamId)}</span>`;
  elements.dialogContent.innerHTML = `
    <section class="notice"><strong>Profile context only.</strong> This aggregates only the matches present in your local library and is not a global verdict.</section>
    <div class="report-meta">
      <div class="meta-box"><small>Analyzed matches</small><strong>${player.matches}</strong></div>
      <div class="meta-box"><small>Review priority</small><strong>${player.aggregatePriority ?? player.highestScore}</strong></div>
      <div class="meta-box"><small>Review matches</small><strong>${player.reviewMatches || 0}</strong></div>
      <div class="meta-box"><small>Median coverage</small><strong>${player.medianCoverage || 0}%</strong></div>
      <div class="meta-box"><small>Median score</small><strong>${player.medianScore}</strong></div>
      <div class="meta-box"><small>Highest score</small><strong>${player.highestScore}</strong></div>
      <div class="meta-box"><small>Latest score</small><strong>${player.latestScore}</strong></div>
    </div>
    ${renderFamilyScores(player.familyScores)}
    <div class="section-label">Match history</div>
    <div class="table-wrap">
      <table>
        <thead><tr><th>Match</th><th>Date</th><th class="numeric">Score</th><th>Confidence</th><th>K / D</th><th>Label</th></tr></thead>
        <tbody>
          ${player.matchHistory.map((entry) => `
            <tr data-action="match" data-history-match="${escapeAttribute(entry.matchId)}">
              <td><span class="player-name">${escapeHTML(entry.mapName)}</span></td>
              <td>${formatDate(entry.analyzedAt)}</td>
              <td class="numeric">${scoreBadge(entry.score)}</td>
              <td>${escapeHTML(entry.confidence)}</td>
              <td>${entry.stats.kills} / ${entry.stats.deaths}</td>
              <td>${escapeHTML(entry.label)}</td>
            </tr>`).join('')}
        </tbody>
      </table>
    </div>`;
  elements.dialogContent.querySelectorAll('[data-history-match]').forEach((row) => {
    row.addEventListener('click', () => openMatch(row.dataset.historyMatch));
  });
}

function openDialogLoading(title) {
  elements.dialogTitle.innerHTML = `<p class="eyebrow">Loading</p><h2>${escapeHTML(title)}</h2>`;
  elements.dialogContent.innerHTML = '<div class="loading-row"><span class="spinner" aria-hidden="true"></span><span>Loading local data…</span></div>';
  if (!elements.dialog.open) elements.dialog.showModal();
}

function renderDialogError(error) {
  elements.dialogContent.innerHTML = `<section class="notice"><strong>Could not load details.</strong> ${escapeHTML(error.message)}</section>`;
}

function emptyState(code, title, body) {
  return `
    <div class="empty-panel">
      <div class="empty-panel-inner">
        <span class="empty-glyph">${escapeHTML(code)}</span>
        <strong>${escapeHTML(title)}</strong>
        <p>${escapeHTML(body)}</p>
      </div>
    </div>`;
}

function scoreClass(score) {
  if (score >= 75) return 'score-high';
  if (score >= 30) return 'score-mid';
  return 'score-low';
}

function scoreBadge(score, title = '') {
  const normalized = Math.max(0, Math.min(100, Math.round(Number(score) || 0)));
  const titleAttribute = title ? ` title="${escapeAttribute(title)}"` : '';
  return `<span class="score-badge ${scoreClass(normalized)}" role="meter" aria-label="Review priority ${normalized} out of 100" aria-valuemin="0" aria-valuemax="100" aria-valuenow="${normalized}"${titleAttribute}>${normalized}</span>`;
}

function formatDate(value) {
  if (!value) return 'Unknown date';
  const date = new Date(value);
  if (Number.isNaN(date.valueOf())) return 'Unknown date';
  return new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' }).format(date);
}

function formatDateShort(value) {
  if (!value) return 'DATE UNKNOWN';
  const date = new Date(value);
  if (Number.isNaN(date.valueOf())) return 'DATE UNKNOWN';
  return new Intl.DateTimeFormat(undefined, { dateStyle: 'medium' }).format(date);
}

function formatDuration(seconds) {
  const total = Math.max(0, Math.round(Number(seconds) || 0));
  const minutes = Math.floor(total / 60);
  const remainder = total % 60;
  return `${minutes}:${String(remainder).padStart(2, '0')}`;
}

function formatTimestamp(seconds) {
  const total = Math.max(0, Number(seconds) || 0);
  const minutes = Math.floor(total / 60);
  const remainder = Math.floor(total % 60);
  return `${minutes}:${String(remainder).padStart(2, '0')}`;
}

function formatBytes(bytes) {
  const value = Number(bytes) || 0;
  if (value < 1024) return `${value} B`;
  if (value < 1024 * 1024) return `${(value / 1024).toFixed(1)} KB`;
  return `${Math.round(value / 1024 / 1024)} MB`;
}

function formatMetric(value) {
  const number = Number(value);
  if (!Number.isFinite(number)) return 'n/a';
  if (Math.abs(number) >= 100) return number.toFixed(0);
  return number.toFixed(2).replace(/\.00$/, '');
}

function humanize(value) {
  return String(value || '')
    .replace(/[-_]/g, ' ')
    .replace(/([a-z])([A-Z])/g, '$1 $2')
    .replace(/^./, (character) => character.toUpperCase());
}

function escapeHTML(value) {
  return String(value ?? '').replace(/[&<>'"]/g, (character) => ({
    '&': '&amp;',
    '<': '&lt;',
    '>': '&gt;',
    "'": '&#39;',
    '"': '&quot;',
  })[character]);
}

function escapeAttribute(value) {
  return escapeHTML(value);
}
