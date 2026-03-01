import { createSignal, createEffect, createContext, useContext, type Component, For, Show, onMount, ParentComponent } from "solid-js";
import { Router, Route, useNavigate, useParams } from "@solidjs/router";

interface NavItem {
  id: string;
  label: string;
  icon: string;
  path: string;
}

interface Workflow {
  workflowname: string;
  workflowdescription: string;
  integrationtype: string;
  active: string;
  clientprefix: string;
  routingkey: string;
  timeout: number;
  multithread: number;
  lastmodified: string;
}

interface MonitoringProcess {
  monitoringProcessId: string;
  processType: string;
  integrationIdentifier: string;
  resultStatus: string;
  startDateTime: string;
  endDateTime: string;
  job: boolean;
  clientPrefix: string;
  totalBytes: number;
}

interface LogLine {
  id: number;
  timestamp: string;
  level: string;
  msg: string;
  hasDetails: boolean;
  clientPrefix: string;
  monitoringProcessId: string;
  actionName: string;
  actionType: string;
}

const navGroups: { title: string; items: NavItem[] }[] = [
  {
    title: "Principal",
    items: [
      { id: "consulta-api", label: "Consulta API", icon: "◎", path: "/consulta-api" },
      { id: "envio-rest", label: "Envio de Dados REST", icon: "⇄", path: "/envio-rest" },
      { id: "envio-soap", label: "Envio de Dados SOAP", icon: "☰", path: "/envio-soap" },
      { id: "rest-soap", label: "REST para SOAP", icon: "⟲", path: "/rest-soap" },
    ],
  },
  {
    title: "Configurações",
    items: [
      { id: "fluxo", label: "Fluxo de integração", icon: "⤳", path: "/workflows" },
      { id: "cadastro-db", label: "Cadastro DB", icon: "▤", path: "/cadastro-db" },
      { id: "credenciais", label: "Credenciais", icon: "⚷", path: "/credenciais" },
    ],
  },
  {
    title: "Dados",
    items: [
      { id: "de-para", label: "De/Para", icon: "↔", path: "/de-para" },
      { id: "parametros", label: "Parâmetros", icon: "⚙", path: "/parametros" },
      { id: "sequencias", label: "Sequências", icon: "№", path: "/sequencias" },
    ],
  },
];

interface AppContextValue {
  baseUrl: () => string;
  tenant: () => string;
  isDark: () => boolean;
  toggleTheme: () => void;
  setShowTenantModal: (v: boolean) => void;
  showTenantModal: () => boolean;
  setTenant: (v: string) => void;
  setBaseUrl: (v: string) => void;
}

const AppContext = createContext<AppContextValue>();

const useApp = () => {
  const ctx = useContext(AppContext);
  if (!ctx) throw new Error("useApp must be used within AppProvider");
  return ctx;
};

const Layout: ParentComponent = (props) => {
  const app = useApp();
  
  return (
    <div class="app-layout">
      <header class="topbar">
        <span class="topbar-brand">GOHNNECT</span>
        
        <span class="topbar-label">Base URL</span>
        <input
          type="text"
          value={app.baseUrl()}
          onInput={(e) => app.setBaseUrl(e.currentTarget.value)}
          style={{ width: "200px" }}
        />
        
        <span class="topbar-label">Tenant</span>
        <input
          type="text"
          value={app.tenant()}
          onInput={(e) => app.setTenant(e.currentTarget.value)}
          style={{ width: "120px" }}
        />
        
        <div class="topbar-spacer" />
        
        <button 
          class="theme-toggle" 
          onClick={app.toggleTheme}
          title={app.isDark() ? "Switch to light mode" : "Switch to dark mode"}
        >
          {app.isDark() ? "☀" : "☾"}
        </button>
        
        <button class="btn-primary" onClick={() => app.setShowTenantModal(true)}>
          Trocar Tenant
        </button>
      </header>

      <nav class="sidebar">
        <div class="sidebar-header">
          <span>Navegação</span>
        </div>
        
        <For each={navGroups}>
          {(group) => (
            <div class="nav-group">
              <div class="nav-group-title">{group.title}</div>
              <For each={group.items}>
                {(item) => (
                  <a href={item.path} class="nav-item">
                    <span class="nav-item-icon">{item.icon}</span>
                    <span>{item.label}</span>
                  </a>
                )}
              </For>
            </div>
          )}
        </For>
      </nav>

      <main class="main-content">
        {props.children}
      </main>

      <Show when={app.showTenantModal()}>
        <div class="modal-overlay" onClick={() => app.setShowTenantModal(false)}>
          <div class="modal" onClick={(e) => e.stopPropagation()}>
            <h3>Selecionar Tenant</h3>
            <div class="form-group">
              <label>Tenant atual</label>
              <input
                type="text"
                value={app.tenant()}
                onInput={(e) => app.setTenant(e.currentTarget.value)}
              />
            </div>
            <div class="modal-actions">
              <button class="btn-ghost" onClick={() => app.setShowTenantModal(false)}>
                Cancelar
              </button>
              <button class="btn-primary" onClick={() => app.setShowTenantModal(false)}>
                Confirmar
              </button>
            </div>
          </div>
        </div>
      </Show>
    </div>
  );
};

const AppContent: Component = () => {
  const [tenant, setTenant] = createSignal("acme");
  const [baseUrl, setBaseUrl] = createSignal("http://localhost:8080");
  const [isDark, setIsDark] = createSignal(true);
  const [showTenantModal, setShowTenantModal] = createSignal(false);

  const ctxValue: AppContextValue = {
    baseUrl,
    tenant,
    isDark,
    toggleTheme: () => setIsDark(!isDark()),
    setShowTenantModal,
    showTenantModal,
    setTenant,
    setBaseUrl,
  };

  onMount(() => {
    const saved = localStorage.getItem("gohnnect-theme");
    if (saved) {
      setIsDark(saved === "dark");
    }
    applyTheme(isDark());
  });

  createEffect(() => {
    applyTheme(isDark());
    localStorage.setItem("gohnnect-theme", isDark() ? "dark" : "light");
  });

  const applyTheme = (dark: boolean) => {
    if (dark) {
      document.documentElement.classList.remove("light");
    } else {
      document.documentElement.classList.add("light");
    }
  };

  return (
    <AppContext.Provider value={ctxValue}>
      <Router root={Layout}>
        <Route path="/" component={Welcome} />
        <Route path="/consulta-api" component={() => <Placeholder title="Consulta API" />} />
        <Route path="/envio-rest" component={() => <Placeholder title="Envio de Dados REST" />} />
        <Route path="/envio-soap" component={() => <Placeholder title="Envio de Dados SOAP" />} />
        <Route path="/rest-soap" component={() => <Placeholder title="REST para SOAP" />} />
        <Route path="/cadastro-db" component={() => <Placeholder title="Cadastro DB" />} />
        <Route path="/credenciais" component={() => <Placeholder title="Credenciais" />} />
        <Route path="/de-para" component={() => <Placeholder title="De/Para" />} />
        <Route path="/parametros" component={() => <Placeholder title="Parâmetros" />} />
        <Route path="/sequencias" component={() => <Placeholder title="Sequências" />} />
        <Route path="/workflows" component={WorkflowsPage} />
        <Route path="/workflows/new" component={NewWorkflowPage} />
        <Route path="/workflows/:name/logs" component={WorkflowLogsPage} />
      </Router>
    </AppContext.Provider>
  );
};

const App: Component = () => {
  return <AppContent />;
};

const Welcome: Component = () => {
  return (
    <div class="welcome">
      <div class="welcome-logo">◈</div>
      <h1>Gohnnect</h1>
      <p>
        Selecione uma opção no menu lateral para gerenciar suas integrações.
      </p>
    </div>
  );
};

const Placeholder: Component<{ title: string }> = (props) => {
  return (
    <>
      <header class="page-header">
        <h1 class="page-title">{props.title}</h1>
      </header>
      <div class="card">
        <p class="text-muted">Em desenvolvimento...</p>
      </div>
    </>
  );
};

const WorkflowsPage: Component = () => {
  const app = useApp();
  const navigate = useNavigate();
  const [workflows, setWorkflows] = createSignal<Workflow[]>([]);
  const [loading, setLoading] = createSignal(false);
  const [showNewWorkflowModal, setShowNewWorkflowModal] = createSignal(false);
  const [searchTerm, setSearchTerm] = createSignal("");

  createEffect(() => {
    fetchWorkflows();
  });

  const fetchWorkflows = async () => {
    setLoading(true);
    try {
      const res = await fetch(`${app.baseUrl()}/${app.tenant()}/workflows`);
      if (res.ok) {
        const data = await res.json();
        setWorkflows(data);
      } else {
        setWorkflows([]);
      }
    } catch (e) {
      console.error(e);
      setWorkflows([]);
    } finally {
      setLoading(false);
    }
  };

  const filteredWorkflows = () => {
    const term = searchTerm().toLowerCase();
    if (!term) return workflows();
    return workflows().filter(w => 
      w.workflowname?.toLowerCase().includes(term) ||
      w.workflowdescription?.toLowerCase().includes(term) ||
      w.integrationtype?.toLowerCase().includes(term)
    );
  };

  const createWorkflow = async () => {
    try {
      const res = await fetch(`${app.baseUrl()}/${app.tenant()}/workflows`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(newWorkflow()),
      });
      if (res.ok) {
        navigate("/workflows");
      }
    } catch (e) {
      console.error(e);
    }
  };

  const executeWorkflow = async (name: string) => {
    try {
      const res = await fetch(`${app.baseUrl()}/${app.tenant()}/${name}`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
      });
      alert(`Execução iniciada: ${res.status}`);
    } catch (e) {
      console.error(e);
    }
  };

  return (
    <>
      <header class="page-header">
        <h1 class="page-title">Fluxo de Integração</h1>
      </header>

      <div class="table-header">
        <button class="btn-primary" onClick={() => navigate("/workflows/new")}>
          + Novo
        </button>
        <button class="btn-ghost" onClick={fetchWorkflows}>
          ↻ Atualizar
        </button>
        <div class="search-box">
          <input
            type="text"
            placeholder="Buscar workflows..."
            value={searchTerm()}
            onInput={(e) => setSearchTerm(e.currentTarget.value)}
          />
        </div>
      </div>

      <div class="card" style={{ padding: 0, "overflow-hidden": true }}>
        <Show when={loading()}>
          <div class="loading-state">Carregando...</div>
        </Show>
        <Show when={!loading()}>
          <table class="data-table">
            <thead>
              <tr>
                <th>Nome</th>
                <th>Descrição</th>
                <th>Tipo</th>
                <th>Ativo</th>
                <th>Rota</th>
                <th>Timeout</th>
                <th>Modificado</th>
                <th>Ações</th>
              </tr>
            </thead>
            <tbody>
              <For each={filteredWorkflows()} fallback={
                <tr><td colspan="8" class="empty-state">Nenhum workflow encontrado</td></tr>
              }>
                {(workflow) => (
                  <tr>
                    <td class="font-mono">{workflow.workflowname}</td>
                    <td>{workflow.workflowdescription || "—"}</td>
                    <td><span class="tag">{workflow.integrationtype}</span></td>
                    <td>
                      <span class={`tag ${workflow.active === "S" ? "tag-active" : "tag-inactive"}`}>
                        {workflow.active === "S" ? "Ativo" : "Inativo"}
                      </span>
                    </td>
                    <td>{workflow.routingkey || "community"}</td>
                    <td>{workflow.timeout}s</td>
                    <td class="text-muted">{workflow.lastmodified ? new Date(workflow.lastmodified).toLocaleString("pt-BR") : "—"}</td>
                    <td>
                      <div class="action-buttons">
                        <button class="btn-icon btn-success" title="Executar" onClick={() => executeWorkflow(workflow.workflowname)}>
                          ▶
                        </button>
                        <button class="btn-icon btn-secondary" title="Editar">
                          ✎
                        </button>
                        <button class="btn-icon btn-ghost" title="Logs" onClick={() => navigate(`/workflows/${workflow.workflowname}/logs`)}>
                          ☰
                        </button>
                      </div>
                    </td>
                  </tr>
                )}
              </For>
            </tbody>
          </table>
        </Show>
      </div>

      <Show when={showNewWorkflowModal()}>
        <div class="modal-overlay" onClick={() => setShowNewWorkflowModal(false)}>
          <div class="modal modal-lg" onClick={(e) => e.stopPropagation()}>
            <h3>Novo Workflow</h3>
            
            <div class="form-row">
              <div class="form-group">
                <label>Nome do Workflow</label>
                <input
                  type="text"
                  value={newWorkflow().workflowname}
                  onInput={(e) => setNewWorkflow({ ...newWorkflow(), workflowname: e.currentTarget.value })}
                  placeholder="my-workflow"
                />
              </div>
              <div class="form-group">
                <label>Tipo de Integração</label>
                <select
                  value={newWorkflow().integrationtype}
                  onChange={(e) => setNewWorkflow({ ...newWorkflow(), integrationtype: e.currentTarget.value })}
                >
                  <option value="REST">REST</option>
                  <option value="JOB">JOB</option>
                </select>
              </div>
            </div>

            <div class="form-group" style={{ "margin-bottom": "12px" }}>
              <label>Descrição</label>
              <input
                type="text"
                value={newWorkflow().workflowdescription}
                onInput={(e) => setNewWorkflow({ ...newWorkflow(), workflowdescription: e.currentTarget.value })}
                placeholder="Descrição do workflow"
              />
            </div>

            <div class="form-row">
              <div class="form-group">
                <label>Ativo</label>
                <select
                  value={newWorkflow().active}
                  onChange={(e) => setNewWorkflow({ ...newWorkflow(), active: e.currentTarget.value })}
                >
                  <option value="S">Sim</option>
                  <option value="N">Não</option>
                </select>
              </div>
              <div class="form-group">
                <label>Routing Key</label>
                <input
                  type="text"
                  value={newWorkflow().routingkey}
                  onInput={(e) => setNewWorkflow({ ...newWorkflow(), routingkey: e.currentTarget.value })}
                  placeholder="community"
                />
              </div>
              <div class="form-group">
                <label>Timeout (s)</label>
                <input
                  type="number"
                  value={newWorkflow().timeout}
                  onInput={(e) => setNewWorkflow({ ...newWorkflow(), timeout: parseInt(e.currentTarget.value) || 30000 })}
                />
              </div>
              <div class="form-group">
                <label>Multithread</label>
                <input
                  type="number"
                  value={newWorkflow().multithread}
                  onInput={(e) => setNewWorkflow({ ...newWorkflow(), multithread: parseInt(e.currentTarget.value) || 1 })}
                />
              </div>
            </div>

            <div class="modal-actions">
              <button class="btn-ghost" onClick={() => setShowNewWorkflowModal(false)}>
                Cancelar
              </button>
              <button class="btn-primary" onClick={createWorkflow}>
                Criar
              </button>
            </div>
          </div>
        </div>
      </Show>
    </>
  );
};

const NewWorkflowPage: Component = () => {
  const app = useApp();
  const navigate = useNavigate();
  const [loading, setLoading] = createSignal(false);
  const [actions, setActions] = createSignal<string[]>([]);
  
  const [workflow, setWorkflow] = createSignal({
    workflowname: "",
    workflowdescription: "",
    integrationtype: "REST",
    active: "S",
    timeout: 30000,
    multithread: 1,
    routingkey: "community",
    starteraction: {} as Record<string, unknown>,
    urlreintegrate: "",
  });

  onMount(() => {
    fetchActions();
  });

  const fetchActions = async () => {
    setLoading(true);
    try {
      const res = await fetch(`${app.baseUrl()}/common/executor/all-actions?clientPrefix=${app.tenant()}`);
      if (res.ok) {
        const data = await res.json();
        setActions(data);
      }
    } catch (e) {
      console.error(e);
    } finally {
      setLoading(false);
    }
  };

  const createWorkflow = async () => {
    try {
      const res = await fetch(`${app.baseUrl()}/${app.tenant()}/workflows`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(workflow()),
      });
      if (res.ok) {
        navigate("/workflows");
      }
    } catch (e) {
      console.error(e);
    }
  };

  const getActionCategories = () => {
    const actionList = actions();
    const categories: Record<string, string[]> = {
      "Fluxo": [],
      "HTTP": [],
      "Dados": [],
      "Database": [],
      "Outros": [],
    };

    const actionLower = (a: string) => a.toLowerCase();
    
    actionList.forEach(action => {
      const a = actionLower(action);
      if (a.includes("if") || a.includes("for") || a.includes("try") || a.includes("catch") || a.includes("goto") || a.includes("label") || a.includes("comment") || a.includes("finalize") || a.includes("return")) {
        categories["Fluxo"].push(action);
      } else if (a.includes("rest") || a.includes("soap") || a.includes("http") || a.includes("oauth") || a.includes("web")) {
        categories["HTTP"].push(action);
      } else if (a.includes("json") || a.includes("xml") || a.includes("convert") || a.includes("string") || a.includes("date") || a.includes("parameter") || a.includes("fromto")) {
        categories["Dados"].push(action);
      } else if (a.includes("database") || a.includes("query") || a.includes("db") || a.includes("sql")) {
        categories["Database"].push(action);
      } else {
        categories["Outros"].push(action);
      }
    });

    return categories;
  };

  return (
    <>
      <header class="page-header">
        <div class="page-header-row">
          <h1 class="page-title">Novo Workflow</h1>
          <button class="btn-ghost" onClick={() => navigate("/workflows")}>
            ← Voltar
          </button>
        </div>
      </header>

      <div class="workflow-builder">
        <div class="workflow-builder-header">
          <div class="header-top">
            <h2>Informações do Workflow</h2>
            <div class="header-actions">
              <button class="btn-ghost" onClick={() => navigate("/workflows")}>
                Cancelar
              </button>
              <button class="btn-primary" onClick={createWorkflow}>
                Criar Workflow
              </button>
            </div>
          </div>
          
          <div class="form-row">
            <div class="form-group">
              <label>Nome do Workflow</label>
              <input
                type="text"
                value={workflow().workflowname}
                onInput={(e) => setWorkflow({ ...workflow(), workflowname: e.currentTarget.value })}
                placeholder="my-workflow"
              />
            </div>
            <div class="form-group">
              <label>Tipo de Integração</label>
              <select
                value={workflow().integrationtype}
                onChange={(e) => setWorkflow({ ...workflow(), integrationtype: e.currentTarget.value })}
              >
                <option value="REST">REST</option>
                <option value="JOB">JOB</option>
              </select>
            </div>
          </div>

          <div class="form-group" style={{ "margin-bottom": "12px" }}>
            <label>Descrição</label>
            <input
              type="text"
              value={workflow().workflowdescription}
              onInput={(e) => setWorkflow({ ...workflow(), workflowdescription: e.currentTarget.value })}
              placeholder="Descrição do workflow"
            />
          </div>

          <div class="form-row">
            <div class="form-group">
              <label>Ativo</label>
              <select
                value={workflow().active}
                onChange={(e) => setWorkflow({ ...workflow(), active: e.currentTarget.value })}
              >
                <option value="S">Sim</option>
                <option value="N">Não</option>
              </select>
            </div>
            <div class="form-group">
              <label>Routing Key</label>
              <input
                type="text"
                value={workflow().routingkey}
                onInput={(e) => setWorkflow({ ...workflow(), routingkey: e.currentTarget.value })}
                placeholder="community"
              />
            </div>
            <div class="form-group">
              <label>Timeout (s)</label>
              <input
                type="number"
                value={workflow().timeout}
                onInput={(e) => setWorkflow({ ...workflow(), timeout: parseInt(e.currentTarget.value) || 30000 })}
              />
            </div>
            <div class="form-group">
              <label>Multithread</label>
              <input
                type="number"
                value={workflow().multithread}
                onInput={(e) => setWorkflow({ ...workflow(), multithread: parseInt(e.currentTarget.value) || 1 })}
              />
            </div>
          </div>
        </div>

        <div class="workflow-builder-content">
          <div class="workflow-builder-section">
            <h2>Fluxo de Ações</h2>
            <p class="text-muted">Selecione uma ação para adicionar ao fluxo.</p>
            
            <Show when={loading()}>
              <div class="loading-state">Carregando ações...</div>
            </Show>

            <Show when={!loading()}>
              <div class="actions-list">
                <For each={Object.entries(getActionCategories())}>
                  {([category, items]) => (
                    <Show when={items.length > 0}>
                      <div class="action-category">
                        <h4>{category}</h4>
                        <For each={items}>
                          {(action) => (
                            <div class="action-item">
                              {action}
                            </div>
                          )}
                        </For>
                      </div>
                    </Show>
                  )}
                </For>
              </div>
            </Show>
          </div>

          <div class="workflow-builder-canvas">
            <h2>Canvas</h2>
            <p class="text-muted">O fluxo será construído aqui.</p>
            <div class="canvas-empty">
              <span>Nenhuma ação adicionada</span>
            </div>
          </div>
        </div>
      </div>
    </>
  );
};

const WorkflowLogsPage: Component = () => {
  const app = useApp();
  const params = useParams();
  const navigate = useNavigate();
  const [executions, setExecutions] = createSignal<MonitoringProcess[]>([]);
  const [loading, setLoading] = createSignal(false);
  const [selectedExecution, setSelectedExecution] = createSignal<MonitoringProcess | null>(null);
  const [executionDetails, setExecutionDetails] = createSignal<unknown>(null);
  const [detailsLoading, setDetailsLoading] = createSignal(false);
  const [viewMode, setViewMode] = createSignal<"parsed" | "json">("parsed");

  createEffect(() => {
    fetchLogs();
  });

  const fetchLogs = async () => {
    setLoading(true);
    try {
      const res = await fetch(`${app.baseUrl()}/${app.tenant()}/monitoring/by-workflow/${params.name}?limit=50`);
      if (res.ok) {
        const data = await res.json();
        setExecutions(data);
      } else {
        setExecutions([]);
      }
    } catch (e) {
      console.error(e);
      setExecutions([]);
    } finally {
      setLoading(false);
    }
  };

  const fetchExecutionDetails = async (exec: MonitoringProcess) => {
    setSelectedExecution(exec);
    setDetailsLoading(true);
    try {
      const res = await fetch(`${app.baseUrl()}/${app.tenant()}/monitoring/${exec.monitoringProcessId}`);
      if (res.ok) {
        const data = await res.json();
        setExecutionDetails(data);
      } else {
        setExecutionDetails(null);
      }
    } catch (e) {
      console.error(e);
      setExecutionDetails(null);
    } finally {
      setDetailsLoading(false);
    }
  };

  const getLogLines = () => {
    const details = executionDetails() as { lines?: LogLine[] } | null;
    if (!details?.lines) return [];
    return details.lines;
  };

  const getGroupedLines = () => {
    const lines = getLogLines();
    const groups: Record<string, LogLine[]> = {};
    lines.forEach((line) => {
      const key = line.actionName || "unknown";
      if (!groups[key]) groups[key] = [];
      groups[key].push(line);
    });
    return groups;
  };

  const actionColors = [
    "#6c7aff", "#34d399", "#f87171", "#fbbf24", "#a78bfa",
    "#60a5fa", "#f472b6", "#4ade80", "#fb923c", "#818cf8"
  ];

  const getActionColor = (actionName: string, index: number) => {
    return actionColors[index % actionColors.length];
  };

  return (
    <>
      <header class="page-header">
        <div class="page-header-row">
          <h1 class="page-title">Logs: {params.name}</h1>
          <button class="btn-ghost" onClick={() => navigate("/workflows")}>
            ← Voltar
          </button>
        </div>
      </header>

      <Show when={!selectedExecution()}>
        <div class="card" style={{ padding: 0, "overflow-hidden": true }}>
          <Show when={loading()}>
            <div class="loading-state">Carregando...</div>
          </Show>
          <Show when={!loading()}>
            <table class="data-table">
              <thead>
                <tr>
                  <th>ID</th>
                  <th>Status</th>
                  <th>Início</th>
                  <th>Fim</th>
                  <th>Tipo</th>
                </tr>
              </thead>
              <tbody>
                <For each={executions()} fallback={
                  <tr><td colspan="5" class="empty-state">Nenhuma execução encontrada</td></tr>
                }>
                  {(exec) => (
                    <tr class="clickable-row" onClick={() => fetchExecutionDetails(exec)}>
                      <td class="font-mono">{exec.monitoringProcessId}</td>
                      <td>
                        <span class={`tag ${exec.resultStatus === "SUCCESS" ? "tag-active" : "tag-inactive"}`}>
                          {exec.resultStatus}
                        </span>
                      </td>
                      <td class="text-muted">{exec.startDateTime ? new Date(exec.startDateTime).toLocaleString("pt-BR") : "—"}</td>
                      <td class="text-muted">{exec.endDateTime ? new Date(exec.endDateTime).toLocaleString("pt-BR") : "—"}</td>
                      <td><span class="tag">{exec.processType}</span></td>
                    </tr>
                  )}
                </For>
              </tbody>
            </table>
          </Show>
        </div>
      </Show>

      <Show when={selectedExecution()}>
        <div class="card">
          <div class="form-row" style={{ "margin-bottom": "16px", "align-items": "center" }}>
            <button class="btn-ghost" onClick={() => setSelectedExecution(null)}>
              ← Voltar
            </button>
            <div class="view-toggle">
              <button 
                class={`toggle-btn ${viewMode() === "parsed" ? "active" : ""}`}
                onClick={() => setViewMode("parsed")}
              >
                Parsed
              </button>
              <button 
                class={`toggle-btn ${viewMode() === "json" ? "active" : ""}`}
                onClick={() => setViewMode("json")}
              >
                JSON
              </button>
            </div>
          </div>
          
          <div class="execution-details">
            <h3>Detalhes da Execução</h3>
            <div class="detail-grid">
              <div class="detail-item">
                <label>ID</label>
                <span class="font-mono">{selectedExecution()?.monitoringProcessId}</span>
              </div>
              <div class="detail-item">
                <label>Status</label>
                <span class={`tag ${selectedExecution()?.resultStatus === "SUCCESS" ? "tag-active" : "tag-inactive"}`}>
                  {selectedExecution()?.resultStatus}
                </span>
              </div>
              <div class="detail-item">
                <label>Tipo</label>
                <span class="tag">{selectedExecution()?.processType}</span>
              </div>
              <div class="detail-item">
                <label>Início</label>
                <span>{selectedExecution()?.startDateTime ? new Date(selectedExecution()!.startDateTime).toLocaleString("pt-BR") : "—"}</span>
              </div>
              <div class="detail-item">
                <label>Fim</label>
                <span>{selectedExecution()?.endDateTime ? new Date(selectedExecution()!.endDateTime).toLocaleString("pt-BR") : "—"}</span>
              </div>
            </div>

            <Show when={detailsLoading()}>
              <div class="loading-state">Carregando detalhes...</div>
            </Show>

            <Show when={!detailsLoading() && executionDetails()}>
              <Show when={viewMode() === "json"}>
                <h4 style={{ "margin-top": "16px", "margin-bottom": "8px" }}>Logs</h4>
                <pre class="log-output">{JSON.stringify(executionDetails(), null, 2)}</pre>
              </Show>

              <Show when={viewMode() === "parsed"}>
                <h4 style={{ "margin-top": "16px", "margin-bottom": "8px" }}>Logs</h4>
                <div class="log-groups">
                  <For each={Object.entries(getGroupedLines())}>
                    {([actionName, lines], index) => (
                      <div class="log-group" style={{ "border-left-color": getActionColor(actionName, index()) }}>
                        <div class="log-group-header">
                          <span class="log-group-title">{actionName}</span>
                          <span class="log-group-count">{lines.length} eventos</span>
                        </div>
                        <For each={lines}>
                          {(line) => (
                            <div class={`log-line log-line-${line.level.toLowerCase()}`}>
                              <div class="log-line-header">
                                <span class={`log-level log-level-${line.level.toLowerCase()}`}>{line.level}</span>
                                <span class="log-timestamp">{line.timestamp ? new Date(line.timestamp).toLocaleTimeString("pt-BR") : "—"}</span>
                              </div>
                              <div class="log-message">{line.msg}</div>
                            </div>
                          )}
                        </For>
                      </div>
                    )}
                  </For>
                </div>
              </Show>
            </Show>
          </div>
        </div>
      </Show>
    </>
  );
};

export default App;
