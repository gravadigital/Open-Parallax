/* Open Parallax · propuesta navegable — núcleo: estado, idioma, datos, navegación */

function store(k, v) { try { if (v === undefined) return localStorage.getItem(k); localStorage.setItem(k, v); } catch (e) { return null; } }

const S = {
  lang: store('op-lang') === 'en' ? 'en' : 'es',
  route: 'inicio',
  logged: false,
  menu: false,
  map: false,
  who: 'part',                // Cómo funciona: 'part' (participo) u 'org' (organizo)
  stage: 'votacion',          // etapa que se previsualiza en el detalle del evento
  filter: 'todos', q: '',
  vote: { order: ['P-027', 'P-014', 'P-041', 'P-033', 'P-058', 'P-021'], read: ['P-027', 'P-014'], conf: [], open: null, sent: false, confirm: false },
  part: { sent: false, file: false, commit: false },
  create: { step: 1, cat: 'otra', name: '', org: '', desc: '', k: 6, open: '2027-01-11', close: '2027-02-15', vclose: '2027-03-08', cap: 150, done: false },
  prof: false,                // menú del ícono de perfil
  view: store('op-view') === 'list' ? 'list' : 'grid',   // Eventos: cuadrícula o lista
};

const L = (es, en) => (S.lang === 'es' ? es : en);
const num = (x, d = 0) => Number(x).toLocaleString(S.lang === 'es' ? 'es-AR' : 'en-US', { minimumFractionDigits: d, maximumFractionDigits: d });
const esc = (s) => String(s).replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]));
function fdate(iso) {
  const d = new Date(iso + 'T12:00:00');
  return d.toLocaleDateString(S.lang === 'es' ? 'es-ES' : 'en-GB', { day: 'numeric', month: 'short' }).replace('.', '');
}

/* ── Iconos de línea ── */
const IC = {
  upload: '<path d="M12 15V4M7 9l5-5 5 5"/><path d="M4 15v3a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-3"/>',
  inbox: '<path d="M4 13l2.5-7h11L20 13v5a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2z"/><path d="M4 13h4l1.5 2h5L16 13h4"/>',
  sort: '<path d="M8 5v14M4 9l4-4 4 4M16 19V5M12 15l4 4 4-4"/>',
  trophy: '<path d="M8 4h8v5a4 4 0 0 1-8 0z"/><path d="M8 6H5a3 3 0 0 0 3 4M16 6h3a3 3 0 0 1-3 4M12 13v4M8 20h8"/>',
  shield: '<path d="M12 3l7 3v6c0 4.4-3 8-7 9-4-1-7-4.6-7-9V6z"/><path d="M9 12l2 2 4-4"/>',
  eyeoff: '<path d="M3 3l18 18"/><path d="M10.6 6.1A9.7 9.7 0 0 1 12 6c5 0 9 6 9 6a17 17 0 0 1-2.6 3.2M6.6 6.6C4.3 8.1 3 12 3 12s4 6 9 6c1.5 0 2.9-.4 4.1-1"/><path d="M9.9 9.9a3 3 0 0 0 4.2 4.2"/>',
  check: '<path d="M5 12.5l4.5 4.5L19 7.5"/>',
  arrow: '<path d="M5 12h14M13 6l6 6-6 6"/>',
  back: '<path d="M19 12H5M11 6l-6 6 6 6"/>',
  clock: '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>',
  up: '<path d="M12 19V5M6 11l6-6 6 6"/>',
  down: '<path d="M12 5v14M6 13l6 6 6-6"/>',
  grip: '<circle cx="9" cy="6" r="1"/><circle cx="15" cy="6" r="1"/><circle cx="9" cy="12" r="1"/><circle cx="15" cy="12" r="1"/><circle cx="9" cy="18" r="1"/><circle cx="15" cy="18" r="1"/>',
  flag: '<path d="M5 21V4h11l-2 4 2 4H5"/>',
  menu: '<path d="M4 7h16M4 12h16M4 17h16"/>',
  close: '<path d="M6 6l12 12M18 6L6 18"/>',
  map: '<rect x="4" y="4" width="6" height="6" rx="1"/><rect x="14" y="4" width="6" height="6" rx="1"/><rect x="4" y="14" width="6" height="6" rx="1"/><rect x="14" y="14" width="6" height="6" rx="1"/>',
  search: '<circle cx="11" cy="11" r="6.5"/><path d="M16 16l4 4"/>',
  link: '<path d="M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1"/>',
  mail: '<rect x="3" y="5" width="18" height="14" rx="2"/><path d="M3 7l9 6 9-6"/>',
  bell: '<path d="M6 16v-5a6 6 0 0 1 12 0v5l2 2H4zM10 21h4"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  info: '<circle cx="12" cy="12" r="9"/><path d="M12 11v5M12 8h.01"/>',
  doc: '<path d="M6 3h8l4 4v14H6z"/><path d="M14 3v4h4M9 12h6M9 16h4"/>',
  flask: '<path d="M9 3h6M10 3v6l-5 9a2 2 0 0 0 1.8 3h10.4a2 2 0 0 0 1.8-3l-5-9V3"/><path d="M7.5 15h9"/>',
  code: '<path d="M8 7l-5 5 5 5M16 7l5 5-5 5M14 4l-4 16"/>',
  pulse: '<path d="M3 12h4l2-5 4 10 2-5h6"/>',
  school: '<path d="M2 9l10-5 10 5-10 5z"/><path d="M6 11v5c3 2.5 9 2.5 12 0v-5"/>',
  palette: '<path d="M12 3a9 9 0 1 0 0 18c1.6 0 2.2-1.2 1.6-2.4-.7-1.4.3-2.6 1.7-2.6H18a3 3 0 0 0 3-3c0-5.5-4-10-9-10z"/><circle cx="7.5" cy="11" r="1"/><circle cx="10" cy="7" r="1"/><circle cx="15" cy="7.5" r="1"/>',
  leaf: '<path d="M5 19C5 10 11 5 20 5c0 9-5 15-14 15"/><path d="M5 19l8-8"/>',
  briefcase: '<rect x="3" y="7" width="18" height="13" rx="2"/><path d="M9 7V5h6v2M3 12h18"/>',
  tool: '<path d="M14.7 6.3a4 4 0 0 0-5.4 5.4L3 18l3 3 6.3-6.3a4 4 0 0 0 5.4-5.4l-2.5 2.5-2.5-.6-.6-2.5z"/>',
  category: '<rect x="4" y="4" width="6" height="6" rx="1"/><rect x="14" y="4" width="6" height="6" rx="1"/><rect x="4" y="14" width="6" height="6" rx="1"/><circle cx="17" cy="17" r="3"/>',
  users: '<circle cx="9" cy="8" r="3.2"/><path d="M3 20c0-3.3 2.7-6 6-6s6 2.7 6 6"/><path d="M16 4.6a3 3 0 0 1 0 6M21 20c0-2.6-1.6-4.9-4-5.7"/>',
  share: '<circle cx="18" cy="5" r="2.5"/><circle cx="6" cy="12" r="2.5"/><circle cx="18" cy="19" r="2.5"/><path d="M8.2 10.8l7.6-4.4M8.2 13.2l7.6 4.4"/>',
  calc: '<rect x="5" y="3" width="14" height="18" rx="2"/><path d="M8 7h8M8 12h.01M12 12h.01M16 12h.01M8 16h.01M12 16h.01M16 16h.01"/>',
  telescope: '<path d="M4 14l11-6 2 4-11 6z"/><path d="M15 8l3-1.5 2 4-3 1.5M9 17l-2 4M11 16l2 5"/>',
  mic: '<rect x="9" y="3" width="6" height="11" rx="3"/><path d="M5 11a7 7 0 0 0 14 0M12 18v3"/>',
  coins: '<ellipse cx="12" cy="6" rx="7" ry="3"/><path d="M5 6v6c0 1.7 3.1 3 7 3s7-1.3 7-3V6M5 12v6c0 1.7 3.1 3 7 3s7-1.3 7-3v-6"/>',
};
const ic = (n, cls = '') => `<svg class="ic ${cls}" viewBox="0 0 24 24" aria-hidden="true">${IC[n]}</svg>`;

/* Logo de la web actual */
let logoN = 0;
function logo() {
  const id = 'oplg' + (logoN++);
  return `<svg viewBox="0 0 52 55" aria-hidden="true"><defs><linearGradient id="${id}" x1="50.8936" y1="4.10639" x2="1.10638" y2="54.4468" gradientUnits="userSpaceOnUse"><stop stop-color="#35D6F2"/><stop offset="1" stop-color="#6E5BF2"/></linearGradient></defs><path fill="url(#${id})" d="M5.53223 55H0V49.4678H5.53223V55ZM15.4893 48.3613H7.74512V40.6172H15.4893V48.3613ZM27.6592 39.5107H17.7021V29.5527H27.6592V39.5107ZM52 39.5107H42.043V29.5527H52V39.5107ZM38.7236 26.2344H28.7656V16.2764H38.7236V26.2344ZM52 26.2344H42.043V16.2764H52V26.2344ZM38.7236 12.957H28.7656V3H38.7236V12.957ZM52 12.957H42.043V3H52V12.957Z"/></svg><span class="logo-wm"><span>OPEN</span> <span class="logo-acc">PARALLAX</span></span>`;
}

/* ── Datos de ejemplo ── */
const EVENTS = [
  { id: 'EVT-0142', name: 'Distributed Telescope Time Allocation 2027', nameEn: 'Distributed Telescope Time Allocation 2027', org: 'Observatorio Cerro Azul', cat: 'ciencia', stage: 'vot', n: 128, cap: 150, k: 6, date: '2026-12-14', go: 'evento' },
  { id: 'EVT-0151', name: 'Congreso Andino de Astrofísica 2027 · Charlas', nameEn: 'Andean Astrophysics Congress 2027 · Talks', org: 'Sociedad Andina de Astronomía', cat: 'ciencia', stage: 'part', n: 64, cap: 220, k: 5, date: '2027-01-20', go: 'evento' },
  { id: 'EVT-0149', name: 'Fondo Semilla de Ciencia Abierta 2027', nameEn: 'Open Science Seed Fund 2027', org: 'Fundación Datos Comunes', cat: 'ciencia', stage: 'part', n: 37, cap: 120, k: 6, date: '2027-01-08', go: 'evento' },
  { id: 'EVT-0147', name: 'Grants de Infraestructura Open Source · Ronda 3', nameEn: 'Open Source Infrastructure Grants · Round 3', org: 'Colectivo Código Común', cat: 'tecnologia', stage: 'vot', n: 211, cap: 250, k: 7, date: '2026-12-19', go: 'evento' },
  { id: 'EVT-0146', name: 'Hackathon Cielo Abierto', nameEn: 'Open Sky Hackathon', org: 'Red Astro Ciudadana', cat: 'ambiente', stage: 'part', n: 22, cap: 60, k: 4, date: '2026-12-22', go: 'evento' },
  { id: 'EVT-0138', name: 'Becas de Instrumentación 2026', nameEn: 'Instrumentation Fellowships 2026', org: 'Instituto de Óptica del Sur', cat: 'ingenieria', stage: 'res', n: 52, cap: 60, k: 6, date: '2026-11-03', go: 'resultados' },
  { id: 'EVT-0131', name: 'Workshop de Radioastronomía · Pósters', nameEn: 'Radio Astronomy Workshop · Posters', org: 'Grupo de Radio Llano Alto', cat: 'ciencia', stage: 'res', n: 89, cap: 100, k: 5, date: '2026-10-17', go: 'resultados' },
];
/* Categorías de convocatoria: [nombre ES, nombre EN, ícono, color, fondo del ícono] */
const CATS = {
  ciencia: ['Ciencia e investigación', 'Science and research', 'flask', '#1f5fbf', '#d6e4f9'],
  tecnologia: ['Tecnología', 'Technology', 'code', '#0e7490', '#cdebf2'],
  salud: ['Salud', 'Health', 'pulse', '#c2364b', '#f8d5da'],
  educacion: ['Educación', 'Education', 'school', '#9a6414', '#f7e3bd'],
  arte: ['Arte, cultura y diseño', 'Arts, culture and design', 'palette', '#c2482a', '#f8d6ca'],
  ambiente: ['Ambiente y agro', 'Environment and agriculture', 'leaf', '#2f7d3a', '#d3ebd0'],
  negocios: ['Negocios y emprendimiento', 'Business and entrepreneurship', 'briefcase', '#2b3a55', '#d9dee8'],
  sociedad: ['Sociedad y gobierno', 'Society and government', 'users', '#b8397a', '#f4d1e3'],
  ingenieria: ['Ingeniería e industria', 'Engineering and industry', 'tool', '#525a68', '#dde1e7'],
  otra: ['Otra', 'Other', 'category', '#4b3fa8', '#dcd7f6'],
};
const catName = (k) => L(CATS[k][0], CATS[k][1]);
const catIcon = (k, size = 40) => { const c = CATS[k]; return `<span class="cat-ic" style="width:${size}px;height:${size}px;background:${c[4]};color:${c[3]};box-shadow:inset 0 0 0 1px color-mix(in srgb, ${c[3]} 28%, transparent)" title="${catName(k)}">${ic(c[2])}</span>`; };

const STAGE = {
  part: () => ({ cls: 'st-part', label: L('Inscripción abierta', 'Open for entries'), cta: L('Participar', 'Take part'), dl: L('Cierra la inscripción', 'Entries close') }),
  vot: () => ({ cls: 'st-vot', label: L('En votación', 'Voting'), cta: L('Ver evento', 'View event'), dl: L('Cierra la votación', 'Voting closes') }),
  res: () => ({ cls: 'st-res', label: L('Finalizado', 'Finished'), cta: L('Ver resultados', 'See results'), dl: L('Resultados del', 'Results from') }),
};
const pill = (st) => { const s = STAGE[st](); return `<span class="pill ${s.cls}"><i></i>${s.label}</span>`; };

const PROPOSALS = {
  'P-014': { t: ['Detección de exoplanetas con redes neuronales', 'Exoplanet detection with neural networks'], pages: 12, a: ['Proponemos observar 14 posibles exoplanetas detectados por un modelo entrenado con datos públicos, para confirmar o descartar cada uno.', 'We propose to observe 14 possible exoplanets flagged by a model trained on public data, to confirm or rule out each one.'] },
  'P-021': { t: ['Aerosoles en cuencas andinas', 'Aerosols in Andean basins'], pages: 9, a: ['Medir cómo los aerosoles afectan la calidad del cielo en tres cuencas de la región.', 'Measure how aerosols affect sky quality across three basins in the region.'] },
  'P-027': { t: ['Protocolo abierto para radiosondas', 'Open protocol for radiosondes'], pages: 16, a: ['Probar en campo un protocolo abierto de transmisión de datos y compararlo con lanzamientos de referencia.', 'Field-test an open data transmission protocol and compare it with reference launches.'] },
  'P-033': { t: ['Clasificación de estrellas variables', 'Classifying variable stars'], pages: 11, a: ['Seguir 40 estrellas variables para armar un conjunto de datos abierto y etiquetado.', 'Follow 40 variable stars to build an open, labelled dataset.'] },
  'P-041': { t: ['Índice de calidad del cielo urbano', 'Urban sky quality index'], pages: 7, a: ['Calibrar fotómetros ciudadanos con mediciones profesionales para publicar un índice de brillo del cielo.', 'Calibrate citizen photometers against professional measurements to publish a sky-brightness index.'] },
  'P-058': { t: ['Espectroscopía de cometas', 'Comet spectroscopy'], pages: 14, a: ['Tomar espectros de dos cometas que se acercan para ver cómo cambia su composición.', 'Take spectra of two approaching comets to see how their composition changes.'] },
};
const pt = (c) => L(PROPOSALS[c].t[0], PROPOSALS[c].t[1]);
const RESULTS = [
  ['P-027', 0.93], ['P-112', 0.92], ['P-014', 0.9], ['P-088', 0.86], ['P-041', 0.84],
  ['P-073', 0.81], ['P-009', 0.8], ['P-120', 0.77], ['P-033', 0.75], ['P-095', 0.73], ['P-058', 0.7], ['P-046', 0.69],
];
const EXTRA = {
  'P-112': ['Binarias de rayos X', 'X-ray binaries'], 'P-088': ['Nubes moleculares en Carina', 'Molecular clouds in Carina'],
  'P-073': ['Asteroides cercanos a la Tierra', 'Near-Earth asteroids'], 'P-009': ['Núcleos activos de galaxias', 'Active galactic nuclei'],
  'P-120': ['Enanas blancas magnéticas', 'Magnetic white dwarfs'], 'P-095': ['Cúmulos de estrellas jóvenes', 'Young star clusters'],
  'P-046': ['Ocultaciones estelares', 'Stellar occultations'],
};
const rt = (c) => (PROPOSALS[c] ? pt(c) : L(EXTRA[c][0], EXTRA[c][1]));

/* ── Navegación ── */
const ROUTES = {};
const NAV = [['inicio', () => L('Inicio', 'Home')], ['eventos', () => L('Eventos', 'Events')], ['como-funciona', () => L('Cómo funciona', 'How it works')]];
const MAP = () => [
  [L('Público', 'Public'), [
    ['inicio', L('Inicio', 'Home'), L('Corto: qué es, los 4 pasos y eventos abiertos.', 'Short: what it is, the 4 steps and open events.')],
    ['como-funciona', L('Cómo funciona', 'How it works'), L('El proceso según participés u organicés, sin tecnicismos.', 'The process whether you take part or organize, no jargon.')],
    ['eventos', L('Eventos', 'Events'), L('Explorar eventos en cuadrícula o en lista.', 'Browse events as a grid or a list.')],
    ['ingresar', L('Iniciar sesión', 'Sign in'), L('Con Google o con email y contraseña.', 'With Google or email and password.')],
    ['registro', L('Crear cuenta', 'Sign up'), L('Nombre, email y contraseña.', 'Name, email and password.')],
  ]],
  [L('Participante', 'Participant'), [
    ['evento', L('Detalle de evento', 'Event detail'), L('“Estás acá” y qué tenés que hacer ahora.', '“You are here” and what to do now.')],
    ['participar', L('Enviar propuesta', 'Submit proposal'), L('Formulario con aviso claro de que después vas a evaluar.', 'Form that clearly says you’ll review later.')],
    ['votar', L('Votar', 'Vote'), L('Leer y ordenar, en tres pasos.', 'Read and rank, in three steps.')],
    ['resultados', L('Resultados', 'Results'), L('El ranking aparece directo en la página del evento.', 'The ranking shows right on the event page.')],
    ['panel', L('Mi espacio', 'My space'), L('Lo que tenés pendiente.', 'What you have pending.')],
  ]],
  [L('Organizador', 'Organizer'), [
    ['crear', L('Crear evento', 'Create event'), L('Cuatro pasos con vista previa.', 'Four steps with preview.')],
    ['gestion', L('Seguimiento', 'Tracking'), L('Cuánta gente ya votó y qué hacer.', 'How many have voted and what to do.')],
  ]],
];

function header() {
  const r = S.route;
  const cur = (k) => r === k || (k === 'eventos' && ['evento', 'resultados', 'participar', 'votar'].includes(r));
  const right = S.logged
    ? `<a class="btn btn-ob btn-sm hide-m" href="#crear">${ic('plus', 'ic-sm')}${L('Crear evento', 'Create event')}</a><div class="prof hide-m"><button class="avatar" data-act="prof" aria-expanded="${S.prof}" aria-haspopup="menu" aria-label="${L('Menú de perfil', 'Profile menu')}">D</button>${S.prof ? `<div class="prof-menu" role="menu">
        <div class="prof-who"><span class="avatar" style="width:40px;height:40px">D</span><div><b>Dana</b><span>${L('Tu cuenta', 'Your account')}</span></div></div>
        <a role="menuitem" href="#panel">${ic('inbox', 'ic-sm')}${L('Mi espacio', 'My space')}</a>
        <a role="menuitem" href="#inicio" data-act="toast" data-msg="soon">${ic('info', 'ic-sm')}${L('Configuración de la cuenta', 'Account settings')}</a>
        <button role="menuitem" data-act="logout">${ic('back', 'ic-sm')}${L('Cerrar sesión', 'Sign out')}</button>
      </div>` : ''}</div>`
    : `<a class="btn btn-sm hide-m" style="color:#fff" href="#ingresar">${L('Iniciar sesión', 'Sign in')}</a><a class="btn btn-c btn-sm hide-m" href="#registro">${L('Crear cuenta', 'Sign up')}</a>`;
  return `<header class="hdr"><div class="wrap">
    <a class="logo" href="#inicio" aria-label="Open Parallax">${logo()}</a>
    <nav class="nav" aria-label="${L('Principal', 'Main')}">${NAV.map(([k, t]) => `<a href="#${k}" ${cur(k) ? 'aria-current="page"' : ''}>${t()}</a>`).join('')}</nav>
    <div class="hdr-r">${right}
      <div class="lang" role="group" aria-label="${L('Idioma', 'Language')}"><button data-act="lang" data-v="es" aria-pressed="${S.lang === 'es'}">ES</button><button data-act="lang" data-v="en" aria-pressed="${S.lang === 'en'}">EN</button></div>
      <button class="menu-btn" data-act="menu" aria-expanded="${S.menu}" aria-label="${L('Menú', 'Menu')}">${ic(S.menu ? 'close' : 'menu')}</button>
    </div></div>
    <nav class="mnav ${S.menu ? 'open' : ''}" aria-label="${L('Menú móvil', 'Mobile menu')}">${NAV.map(([k, t]) => `<a href="#${k}">${t()}</a>`).join('')}
      ${S.logged ? `<a href="#panel">${L('Mi espacio', 'My space')}</a><a class="btn btn-c" href="#crear">${L('Crear evento', 'Create event')}</a>` : `<a href="#ingresar">${L('Iniciar sesión', 'Sign in')}</a><a class="btn btn-c" href="#registro">${L('Crear cuenta', 'Sign up')}</a>`}</nav>
  </header>`;
}

function footer() {
  return `<footer class="ftr"><div class="wrap">
    <div class="ftr-g">
      <div style="display:grid;gap:14px;align-content:start"><a class="logo" href="#inicio" aria-label="Open Parallax">${logo()}</a><p class="t-sm" style="max-width:34ch">${L('Evaluación entre pares para convocatorias con muchas propuestas.', 'Peer review for calls with many proposals.')}</p></div>
      <div><h4>${L('Producto', 'Product')}</h4><ul><li><a href="#como-funciona">${L('Cómo funciona', 'How it works')}</a></li><li><a href="#eventos">${L('Eventos', 'Events')}</a></li><li><a href="#crear">${L('Crear evento', 'Create event')}</a></li></ul></div>
      <div><h4>${L('Ayuda', 'Help')}</h4><ul><li><a href="#como-funciona">${L('Preguntas frecuentes', 'FAQ')}</a></li><li><a href="#inicio" data-act="toast" data-msg="soon">${L('Contacto', 'Contact')}</a></li></ul></div>
      <div><h4>Legal</h4><ul><li><a href="#inicio" data-act="toast" data-msg="soon">${L('Privacidad', 'Privacy')}</a></li><li><a href="#inicio" data-act="toast" data-msg="soon">${L('Términos', 'Terms')}</a></li><li><a href="#inicio" data-act="toast" data-msg="soon">GitHub</a></li></ul></div>
    </div>
    <div class="ftr-b"><span>© 2026 Open Parallax</span><span class="mono">${L('Propuesta de diseño · v0.3', 'Design proposal · v0.3')}</span></div>
  </div></footer>`;
}

function mapPanel() {
  const btn = `<button class="map-btn" data-act="map" aria-expanded="${S.map}">${ic(S.map ? 'close' : 'map')}${L('Pantallas', 'Screens')}</button>`;
  if (!S.map) return btn;
  let i = 0;
  const groups = MAP().map(([g, items]) => `<h5>${g}</h5>` + items.map(([k, t, d]) => `<a href="#${k}" ${S.route === k ? 'aria-current="page"' : ''}><span class="mono">${String(++i).padStart(2, '0')}</span><b>${t}</b><span>${d}</span></a>`).join('')).join('');
  return `<div class="map" role="dialog" aria-label="${L('Mapa de pantallas', 'Screen map')}">
    <div style="display:flex;justify-content:space-between;gap:12px;align-items:baseline"><b style="color:var(--ink);font-size:15px">${L('Mapa de la propuesta', 'Proposal map')}</b><span class="mono" style="font-size:11px;color:var(--warn)">${L('MAQUETA', 'MOCKUP')}</span></div>
    <p class="t-xs muted" style="margin-top:4px">${L('Todas las pantallas son navegables. Los datos son de ejemplo.', 'Every screen is navigable. Data is illustrative.')}</p>${groups}</div>${btn}`;
}

const TOASTS = {
  soon: () => L('Sección por definir.', 'Section to be defined.'),
  file: () => L('En la maqueta no se abren archivos.', 'Files don’t open in the mockup.'),
  remind: () => L('Recordatorio enviado a 63 personas.', 'Reminder sent to 63 people.'),
  extend: () => L('Plazo extendido 2 días. Avisamos a todos.', 'Deadline extended 2 days. Everyone was notified.'),
  copied: () => L('Enlace copiado', 'Link copied'),
  draft: () => L('Borrador guardado', 'Draft saved'),
};
let toastT;
function toast(msg) {
  const r = document.getElementById('toast-root');
  r.innerHTML = `<div class="toast" role="status">${esc(msg)}</div>`;
  clearTimeout(toastT); toastT = setTimeout(() => (r.innerHTML = ''), 2600);
}

/* Animaciones de página: se cancelan en cada render */
let ANIM = [];
const anim = (fn, ms) => ANIM.push(setTimeout(fn, ms));
function render() {
  ANIM.forEach(clearTimeout); ANIM = [];
  const page = ROUTES[S.route] || ROUTES.inicio;
  logoN = 0;
  document.getElementById('app').innerHTML = page.bare ? `<main id="main">${page()}</main>` + mapPanel() : header() + `<main id="main">${page()}</main>` + footer() + mapPanel();
  document.documentElement.lang = S.lang;
  if (page.after) page.after();
}
function route_() {
  const h = location.hash.slice(1);
  S.route = ROUTES[h] ? h : 'inicio';
  if (['panel', 'votar', 'gestion', 'evento', 'resultados', 'participar'].includes(S.route)) S.logged = true;
  S.menu = false; S.prof = false;
  render();
  window.scrollTo({ top: 0, behavior: 'instant' });
}

const ACTS = {
  lang: (el) => { S.lang = el.dataset.v; store('op-lang', S.lang); render(); },
  menu: () => { S.menu = !S.menu; render(); },
  map: () => { S.map = !S.map; render(); },
  prof: () => { S.prof = !S.prof; render(); },
  logout: () => { S.logged = false; S.prof = false; location.hash = 'inicio'; render(); toast(L('Cerraste sesión', 'Signed out')); },
  toast: (el, e) => { e.preventDefault(); toast(TOASTS[el.dataset.msg]()); },
};
const INPUTS = {};

function boot() {
  document.addEventListener('click', (e) => {
    const el = e.target.closest('[data-act]');
    if (el && ACTS[el.dataset.act]) ACTS[el.dataset.act](el, e);
    else if (S.prof && (!e.target.closest('.prof-menu') || e.target.closest('.prof-menu a'))) { S.prof = false; render(); }
    else if (S.map && !e.target.closest('.map')) { S.map = false; render(); }
  });
  document.addEventListener('input', (e) => { const f = e.target.dataset.in; if (f && INPUTS[f]) INPUTS[f](e.target, e); });
  document.addEventListener('change', (e) => { const f = e.target.dataset.ch; if (f && INPUTS[f]) INPUTS[f](e.target, e); });
  document.addEventListener('submit', (e) => { e.preventDefault(); const f = e.target.dataset.submit; if (f && ACTS[f]) ACTS[f](e.target, e); });
  document.addEventListener('keydown', (e) => { if (e.key === 'Escape') { if (S.prof) { S.prof = false; render(); } else if (S.vote.open) { S.vote.open = null; render(); } else if (S.map) { S.map = false; render(); } } });
  window.addEventListener('hashchange', route_);
  route_();
}
