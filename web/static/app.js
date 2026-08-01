const state = {
  data: null,
  action: null,
};

const $ = (id) => document.getElementById(id);

const ACTION_GROUPS = {
  Work: [
    action("goal.create", "Create goal", ["title", "description:textarea", "priority:priority", "success_criteria:textarea", "labels"]),
    action("goal.update", "Update goal", ["reference", "title", "description:textarea", "priority:priority", "status:goalStatus", "success_criteria:textarea", "labels"]),
    action("goal.close", "Close goal", ["reference", "status:goalCloseStatus", "reason:textarea", "force:checkbox"]),
    action("task.create", "Create task", ["title", "goal", "description:textarea", "type:taskType", "priority:priority", "status:taskInitialStatus", "department", "agents", "reviewer", "acceptance_criteria:textarea", "labels"]),
    action("task.update", "Update task", ["reference", "title", "description:textarea", "type:taskType", "priority:priority", "status:taskStatus", "department", "reviewer", "provider:provider", "acceptance_criteria:textarea", "labels"]),
    action("task.assign", "Assign task", ["reference", "agents", "reviewer", "replace:checkbox"]),
    action("task.unassign", "Unassign task", ["reference", "agent", "all:checkbox", "force:checkbox"]),
    action("task.start", "Start task", ["reference", "agent", "force:checkbox"]),
    action("task.block", "Block task", ["reference", "reason:textarea"]),
    action("task.unblock", "Unblock task", ["reference", "status:unblockStatus"]),
    action("task.complete", "Complete task", ["reference", "summary:textarea", "evidence:textarea", "completed_by", "accept:checkbox", "force:checkbox"]),
    action("task.cancel", "Cancel task", ["reference", "reason:textarea", "force:checkbox"]),
    action("task.review.request", "Request task review", ["reference"]),
    action("task.review.approve", "Approve task review", ["reference", "reviewer", "summary:textarea"]),
    action("task.review.reject", "Reject task review", ["reference", "reviewer", "reason:textarea"]),
    action("plan.create", "Create execution plan", ["goal", "name", "strategy:planStrategy", "include_unassigned:checkbox", "include_blocked:checkbox", "require_orch:checkbox"]),
  ],
  Organization: [
    action("organization.init", "Initialize organization", ["name", "mission:textarea", "default_provider:providerWithAuto", "max_agents:number", "with_cto:checkbox", "provider:provider", "force:checkbox"]),
    action("organization.hire", "Hire agent", ["role", "name", "slug", "provider:providerWithAuto", "department", "reports_to", "mission:textarea", "success_criteria:textarea", "acceptance_criteria:textarea", "inactive:checkbox", "allow_unavailable:checkbox"]),
    action("organization.update", "Update agent", ["reference", "name", "provider:providerWithAuto", "department", "reports_to", "mission:textarea", "status:agentStatus", "allow_unavailable:checkbox"]),
    action("organization.terminate", "Terminate agent", ["reference", "reason:textarea", "reassign_to", "force:checkbox"]),
  ],
  Execution: [
    action("run.prepare", "Prepare run", ["reference", "plan", "agent", "provider:provider", "base_branch", "timeout_minutes:number", "no_worktree:checkbox", "expect_changes:checkbox", "allow_no_changes:checkbox"]),
    action("run.start", "Start run", ["reference", "approve:checkbox", "timeout_minutes:number"]),
    action("run.cleanup", "Clean run", ["reference", "approve:checkbox", "delete_branch:checkbox", "force:checkbox"]),
    action("delivery.prepare", "Prepare delivery", ["reference", "target_branch", "reviewer", "refresh_evidence:checkbox", "adopt_existing:checkbox"]),
    action("delivery.submit", "Submit delivery", ["reference", "reviewer", "summary:textarea", "approve:checkbox"]),
    action("delivery.approve", "Approve delivery", ["reference", "reviewer", "summary:textarea", "approve:checkbox"]),
    action("delivery.reject", "Reject delivery", ["reference", "reviewer", "summary:textarea", "approve:checkbox"]),
    action("delivery.integrate", "Integrate delivery", ["reference", "strategy:mergeStrategy", "message", "target_branch", "approve:checkbox"]),
    action("delivery.verify", "Verify delivery", ["reference", "record_test", "record_check", "refresh_evidence:checkbox", "approve:checkbox"]),
    action("delivery.complete", "Complete delivery", ["reference", "summary:textarea", "evidence:textarea", "completed_by", "accept:checkbox", "approve:checkbox"]),
    action("delivery.cleanup", "Clean delivery", ["reference", "approve:checkbox", "delete_branch:checkbox", "force:checkbox"]),
    action("delivery.abort", "Abort delivery", ["reference", "reason:textarea", "cleanup_worktree:checkbox", "approve:checkbox"]),
  ],
  Memory: [
    action("memory.add", "Add memory", ["category:memoryCategory", "title", "content:textarea", "labels", "source:memorySource"]),
  ],
};

const OPTIONS = {
  priority: ["", "critical", "high", "medium", "low"],
  goalStatus: ["", "draft", "active", "paused", "achieved", "cancelled", "archived"],
  goalCloseStatus: ["achieved", "cancelled"],
  taskType: ["", "product", "architecture", "feature", "bug", "security", "testing", "devops", "documentation", "research", "review", "maintenance", "release"],
  taskStatus: ["", "draft", "ready", "assigned", "in_progress", "blocked", "in_review", "completed", "cancelled", "archived"],
  taskInitialStatus: ["", "draft", "ready"],
  unblockStatus: ["", "assigned", "in_progress"],
  provider: ["", "claude", "codex", "gemini", "shell"],
  providerWithAuto: ["", "auto", "claude", "codex", "gemini", "shell"],
  agentStatus: ["", "active", "inactive", "suspended", "terminated"],
  planStrategy: ["", "dependency-first", "priority-first", "balanced"],
  mergeStrategy: ["", "no_ff", "ff_only"],
  memoryCategory: ["decision", "fact", "lesson"],
  memorySource: ["human", "agent"],
};

document.addEventListener("DOMContentLoaded", () => {
  $("refresh").addEventListener("click", loadDashboard);
  $("action-group").addEventListener("change", renderActionOptions);
  $("action-name").addEventListener("change", renderActionForm);
  $("run-action").addEventListener("click", submitAction);
  $("clear-action").addEventListener("click", () => renderActionForm());
  document.body.addEventListener("click", handleQuickAction);
  initOperations();
  loadDashboard();
});

function action(id, label, fields) {
  return { id, label, fields };
}

async function loadDashboard() {
  $("refresh").disabled = true;
  try {
    const response = await fetch("/api/dashboard", { headers: { Accept: "application/json" } });
    const data = await response.json();
    state.data = data;
    render(data);
  } catch (error) {
    renderError(error);
  } finally {
    $("refresh").disabled = false;
  }
}

function initOperations() {
  $("action-group").innerHTML = Object.keys(ACTION_GROUPS)
    .map((group) => `<option value="${escapeHTML(group)}">${escapeHTML(group)}</option>`)
    .join("");
  renderActionOptions();
}

function renderActionOptions() {
  const group = $("action-group").value || Object.keys(ACTION_GROUPS)[0];
  const actions = ACTION_GROUPS[group] || [];
  $("action-name").innerHTML = actions
    .map((item) => `<option value="${escapeHTML(item.id)}">${escapeHTML(item.label)}</option>`)
    .join("");
  renderActionForm();
}

function renderActionForm(prefill = {}) {
  const selected = selectedAction();
  state.action = selected;
  if (!selected) {
    $("action-form").innerHTML = "";
    return;
  }
  $("operation-status").textContent = selected.id;
  $("action-form").innerHTML = selected.fields.map((field) => renderField(field, prefill)).join("");
}

function selectedAction() {
  const group = $("action-group").value || Object.keys(ACTION_GROUPS)[0];
  const id = $("action-name").value;
  return (ACTION_GROUPS[group] || []).find((item) => item.id === id) || (ACTION_GROUPS[group] || [])[0];
}

function renderField(definition, prefill) {
  const [name, kind = "text"] = definition.split(":");
  const label = labelFor(name);
  const value = prefill[name] ?? "";
  if (kind === "checkbox") {
    return `<label class="checkbox"><input name="${name}" type="checkbox" ${value ? "checked" : ""}> ${escapeHTML(label)}</label>`;
  }
  if (kind === "textarea") {
    return `<label class="wide">${escapeHTML(label)}<textarea name="${name}">${escapeHTML(value)}</textarea></label>`;
  }
  if (kind === "number") {
    return `<label>${escapeHTML(label)}<input name="${name}" type="number" value="${escapeHTML(value)}"></label>`;
  }
  if (OPTIONS[kind]) {
    return `<label>${escapeHTML(label)}<select name="${name}">
      ${OPTIONS[kind].map((option) => `<option value="${escapeHTML(option)}" ${option === value ? "selected" : ""}>${escapeHTML(option || "default")}</option>`).join("")}
    </select></label>`;
  }
  return `<label>${escapeHTML(label)}<input name="${name}" value="${escapeHTML(value)}"></label>`;
}

async function submitAction() {
  const selected = selectedAction();
  if (!selected) return;
  const payload = formPayload();
  $("run-action").disabled = true;
  $("operation-status").textContent = "Running...";
  try {
    const response = await fetch(`/api/actions/${encodeURIComponent(selected.id)}`, {
      method: "POST",
      headers: { "Content-Type": "application/json", Accept: "application/json" },
      body: JSON.stringify(payload),
    });
    const body = await response.json();
    if (!response.ok || !body.ok) {
      throw new Error(body.error || `HTTP ${response.status}`);
    }
    $("operation-status").textContent = "Done";
    $("action-result").textContent = JSON.stringify(body.result, null, 2);
    await loadDashboard();
  } catch (error) {
    $("operation-status").textContent = "Failed";
    $("action-result").textContent = error.message;
  } finally {
    $("run-action").disabled = false;
  }
}

function formPayload() {
  const payload = {};
  const form = $("action-form");
  for (const element of form.elements) {
    if (!element.name) continue;
    if (element.type === "checkbox") {
      payload[element.name] = element.checked;
    } else if (element.type === "number") {
      payload[element.name] = element.value === "" ? 0 : Number(element.value);
    } else {
      payload[element.name] = element.value;
    }
  }
  return payload;
}

function chooseAction(id, prefill = {}) {
  for (const [group, actions] of Object.entries(ACTION_GROUPS)) {
    if (actions.some((item) => item.id === id)) {
      $("action-group").value = group;
      renderActionOptions();
      $("action-name").value = id;
      renderActionForm(prefill);
      document.querySelector("#operations").scrollIntoView({ behavior: "smooth", block: "start" });
      return;
    }
  }
}

function handleQuickAction(event) {
  const button = event.target.closest("[data-action]");
  if (!button) return;
  const actionID = button.getAttribute("data-action");
  const encoded = button.getAttribute("data-prefill") || "";
  let prefill = {};
  if (encoded) {
    try {
      prefill = JSON.parse(decodeURIComponent(encoded));
    } catch {
      prefill = {};
    }
  }
  chooseAction(actionID, prefill);
}

function quick(actionID, label, prefill = {}, danger = false) {
  return `<button class="mini-button ${danger ? "danger-button" : ""}" type="button" data-action="${escapeHTML(actionID)}" data-prefill="${encodeURIComponent(JSON.stringify(prefill))}">${escapeHTML(label)}</button>`;
}

function render(data) {
  const project = data.status?.project || {};
  $("project-name").textContent = project.name || "Foundry";
  $("current-goal").textContent = data.status?.goal || "No current goal recorded";
  $("project-meta").textContent = [
    project.phase && `Phase ${project.phase}`,
    project.milestone && `Milestone ${project.milestone}`,
    project.sprint ? `Sprint ${project.sprint}` : "",
    data.root,
  ].filter(Boolean).join(" · ");

  renderHealth(data);
  renderMetrics(data);
  renderIssues(data);
  renderTasks(data.tasks || []);
  renderGoals(data.goals || []);
  renderRuns(data.runs || []);
  renderDeliveries(data.deliveries || []);
  renderAgents(data.agents || [], data.status?.organization);
  renderMemory(data.memory || {});
  renderChecks(data.runtime?.checks || []);
  $("updated-at").textContent = `Updated ${formatDate(data.generated_at)}`;
}

function renderHealth(data) {
  const pill = $("health-pill");
  const ready = Boolean(data.status?.ready);
  const failures = (data.runtime?.checks || []).filter((check) => !check.ok).length;
  pill.className = "health " + (ready ? "ok" : failures ? "fail" : "warn");
  pill.textContent = ready ? "Ready" : failures ? "Needs attention" : "Degraded";
}

function renderMetrics(data) {
  const status = data.status || {};
  const work = status.work || {};
  const execution = status.execution || {};
  const delivery = status.delivery || {};
  const org = status.organization || {};
  const metrics = [
    ["Active goals", work.active_goals ?? 0],
    ["Total tasks", work.total_tasks ?? data.tasks?.length ?? 0],
    ["Active runs", execution.running ?? 0],
    ["Deliveries", delivery.total ?? 0],
    ["Agents", org.active_agents ?? data.agents?.length ?? 0],
    ["Blocked tasks", work.blocked ?? 0],
    ["Completed tasks", work.completed ?? 0],
    ["Runtime checks", `${passedChecks(data)}/${data.runtime?.checks?.length || 0}`],
  ];
  $("metrics").innerHTML = metrics.map(([label, value]) => `
    <article class="metric">
      <span>${escapeHTML(label)}</span>
      <strong>${escapeHTML(String(value))}</strong>
    </article>
  `).join("");
}

function renderIssues(data) {
  const issues = [...(data.status?.issues || []), ...(data.errors || [])];
  const node = $("issues");
  if (!issues.length) {
    node.classList.add("hidden");
    node.innerHTML = "";
    return;
  }
  node.classList.remove("hidden");
  node.innerHTML = `<strong>Issues</strong><ul>${issues.map((issue) => `<li>${escapeHTML(issue)}</li>`).join("")}</ul>`;
}

function renderTasks(tasks) {
  $("work-summary").textContent = tasks.length ? `${tasks.length} task records` : "Work management not initialized";
  if (!tasks.length) {
    $("tasks").innerHTML = `<tr><td colspan="6" class="muted">No tasks found.</td></tr>`;
    return;
  }
  $("tasks").innerHTML = tasks.map((task) => `
    <tr>
      <td>
        <strong>${escapeHTML(task.title || task.slug || task.id)}</strong>
        <p class="muted">${escapeHTML(task.id || "")}</p>
      </td>
      <td>${badge(task.status)}</td>
      <td>${badge(task.priority)}</td>
      <td>${escapeHTML(task.type || "-")}</td>
      <td>${escapeHTML((task.assignment?.agent_ids || []).join(", ") || "-")}</td>
      <td>
        <div class="quick-actions">
          ${quick("task.assign", "Assign", { reference: task.id })}
          ${quick("task.start", "Start", { reference: task.id })}
          ${quick("task.block", "Block", { reference: task.id })}
          ${quick("task.complete", "Complete", { reference: task.id, accept: true })}
          ${quick("run.prepare", "Prepare Run", { reference: task.id })}
        </div>
      </td>
    </tr>
  `).join("");
}

function renderGoals(goals) {
  if (!goals.length) {
    $("goals").innerHTML = `<div class="empty">No goals found.</div>`;
    return;
  }
  $("goals").innerHTML = goals.map((goal) => `
    <article class="card">
      <div class="row">
        <h3>${escapeHTML(goal.title || goal.slug || goal.id)}</h3>
        ${badge(goal.status)}
      </div>
      <p class="muted">${escapeHTML(goal.description || goal.id || "")}</p>
      <div class="quick-actions">
        ${quick("task.create", "Add Task", { goal: goal.id })}
        ${quick("plan.create", "Plan", { goal: goal.id })}
        ${quick("goal.close", "Close", { reference: goal.id, status: "achieved" })}
      </div>
    </article>
  `).join("");
}

function renderRuns(runs) {
  $("run-summary").textContent = runs.length ? `${runs.length} run records` : "No run store";
  if (!runs.length) {
    $("runs").innerHTML = `<div class="empty">No controlled execution runs found.</div>`;
    return;
  }
  $("runs").innerHTML = runs.slice(0, 8).map((run) => `
    <article class="card">
      <div class="row">
        <h3>${escapeHTML(run.id)}</h3>
        ${badge(run.status)}
      </div>
      <p class="muted">${escapeHTML(run.task_id || "No task")} · ${escapeHTML(run.agent?.slug || run.agent?.provider || "No agent")}</p>
      <div class="quick-actions">
        ${quick("run.start", "Start", { reference: run.id, approve: true })}
        ${quick("delivery.prepare", "Prepare Delivery", { reference: run.id })}
        ${quick("run.cleanup", "Clean", { reference: run.id, approve: true })}
      </div>
    </article>
  `).join("");
}

function renderDeliveries(deliveries) {
  $("delivery-summary").textContent = deliveries.length ? `${deliveries.length} delivery records` : "No delivery store";
  if (!deliveries.length) {
    $("deliveries").innerHTML = `<div class="empty">No reviewed deliveries found.</div>`;
    return;
  }
  $("deliveries").innerHTML = deliveries.slice(0, 8).map((delivery) => `
    <article class="card">
      <div class="row">
        <h3>${escapeHTML(delivery.id)}</h3>
        ${badge(delivery.status)}
      </div>
      <p class="muted">${escapeHTML(delivery.task_id || "No task")} · run ${escapeHTML(delivery.run_id || "-")}</p>
      <div class="quick-actions">
        ${quick("delivery.submit", "Submit", { reference: delivery.id, approve: true })}
        ${quick("delivery.approve", "Approve", { reference: delivery.id, reviewer: delivery.review?.reviewer_id || "human", approve: true })}
        ${quick("delivery.integrate", "Integrate", { reference: delivery.id, approve: true })}
        ${quick("delivery.verify", "Verify", { reference: delivery.id, approve: true })}
        ${quick("delivery.complete", "Complete", { reference: delivery.id, accept: true, approve: true })}
      </div>
    </article>
  `).join("");
}

function renderAgents(agents, organization) {
  $("org-summary").textContent = organization?.initialized
    ? `${organization.name || "Organization"} · ${agents.length} agents`
    : "Organization not initialized";
  if (!agents.length) {
    $("agents").innerHTML = `<div class="empty">No agents found.</div>`;
    return;
  }
  $("agents").innerHTML = agents.map((agent) => `
    <article class="card">
      <div class="row">
        <h3>${escapeHTML(agent.name || agent.slug || agent.id)}</h3>
        ${badge(agent.status)}
      </div>
      <p class="muted">${escapeHTML(agent.role || "-")} · ${escapeHTML(agent.department || "-")}</p>
      <p>${escapeHTML(agent.provider || "provider unknown")}</p>
      <div class="quick-actions">
        ${quick("organization.update", "Update", { reference: agent.id })}
        ${quick("organization.terminate", "Terminate", { reference: agent.id }, true)}
      </div>
    </article>
  `).join("");
}

function renderMemory(memory) {
  const categories = ["decision", "fact", "lesson"];
  const total = categories.reduce((sum, category) => sum + (memory[category]?.length || 0), 0);
  $("memory-summary").textContent = `${total} entries`;
  $("memory-list").innerHTML = categories.map((category) => {
    const entries = memory[category] || [];
    if (!entries.length) {
      return `<article class="card"><h3>${titleCase(category)}</h3><p class="muted">No entries.</p></article>`;
    }
    return `<article class="card">
      <div class="row">
        <h3>${titleCase(category)}</h3>
        <span class="badge">${entries.length}</span>
      </div>
      ${entries.slice(0, 4).map((entry) => `
        <p><strong>${escapeHTML(entry.title)}</strong></p>
        <p class="muted">${escapeHTML(entry.content)}</p>
      `).join("")}
    </article>`;
  }).join("");
}

function renderChecks(checks) {
  if (!checks.length) {
    $("checks").innerHTML = `<div class="empty">Runtime has not been validated.</div>`;
    return;
  }
  $("checks").innerHTML = checks.map((check) => `
    <article class="check">
      <span class="dot ${check.ok ? "ok" : ""}"></span>
      <div>
        <h3>${escapeHTML(check.name)}</h3>
        <p class="muted">${escapeHTML(check.detail || (check.ok ? "OK" : "Failed"))}</p>
      </div>
    </article>
  `).join("");
}

function renderError(error) {
  $("current-goal").textContent = "Dashboard unavailable";
  $("project-meta").textContent = error.message;
  $("health-pill").className = "health fail";
  $("health-pill").textContent = "Error";
}

function badge(value) {
  const text = value || "-";
  const className = ["active", "ready", "succeeded", "approved", "completed", "verified", "cleaned"].includes(text)
    ? "green"
    : ["running", "in_progress", "in_review", "submitted"].includes(text)
      ? "blue"
      : ["blocked", "failed", "invalid", "rejected", "changes_requested"].includes(text)
        ? "red"
        : "amber";
  return `<span class="badge ${className}">${escapeHTML(text)}</span>`;
}

function passedChecks(data) {
  return (data.runtime?.checks || []).filter((check) => check.ok).length;
}

function formatDate(value) {
  if (!value) return "";
  return new Intl.DateTimeFormat(undefined, {
    dateStyle: "medium",
    timeStyle: "short",
  }).format(new Date(value));
}

function titleCase(value) {
  return value.charAt(0).toUpperCase() + value.slice(1);
}

function labelFor(name) {
  const labels = {
    reference: "ID or slug",
    title: "Title",
    slug: "Slug",
    description: "Description",
    priority: "Priority",
    status: "Status",
    goal: "Goal ID or slug",
    type: "Type",
    department: "Department",
    labels: "Labels",
    agent: "Agent ID or slug",
    agents: "Agents",
    reviewer: "Reviewer",
    completed_by: "Completed by",
    summary: "Summary",
    reason: "Reason",
    evidence: "Evidence",
    accept: "Accept criteria",
    approve: "Approve",
    force: "Force",
    replace: "Replace",
    all: "All",
    success_criteria: "Success criteria / capabilities",
    acceptance_criteria: "Acceptance criteria / responsibilities",
    name: "Name",
    role: "Role",
    provider: "Provider",
    mission: "Mission",
    reports_to: "Reports to",
    reassign_to: "Reassign to",
    default_provider: "Default provider",
    with_cto: "Create CTO",
    inactive: "Inactive",
    allow_unavailable: "Allow unavailable",
    max_agents: "Max agents",
    sprint: "Sprint",
    plan: "Plan or milestone",
    strategy: "Strategy",
    include_unassigned: "Include unassigned",
    include_blocked: "Include blocked",
    require_orch: "Require ORCH",
    base_branch: "Base branch",
    target_branch: "Target branch",
    message: "Message",
    timeout_minutes: "Timeout minutes",
    no_worktree: "No worktree",
    expect_changes: "Expect changes",
    allow_no_changes: "Allow no changes",
    delete_branch: "Delete branch",
    refresh_evidence: "Refresh evidence",
    adopt_existing: "Adopt existing",
    record_test: "Record test",
    record_check: "Record check",
    cleanup_worktree: "Cleanup worktree",
    category: "Category",
    content: "Content",
    source: "Source",
  };
  return labels[name] || name.replaceAll("_", " ");
}

function escapeHTML(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#039;");
}
