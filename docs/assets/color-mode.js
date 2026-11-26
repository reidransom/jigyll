(() => {
  const root = document.documentElement;
  const system = matchMedia('(prefers-color-scheme: dark)');
  const registryUrl = new URL('/assets/themes/index.json', document.baseURI);
  const ready = document.readyState === 'loading'
    ? new Promise((resolve) => document.addEventListener('DOMContentLoaded', resolve, { once: true }))
    : Promise.resolve();
  const colorNames = [
    'background', 'foreground', 'card', 'card-foreground', 'popover', 'popover-foreground',
    'primary', 'primary-foreground', 'secondary', 'secondary-foreground', 'muted',
    'muted-foreground', 'accent', 'accent-foreground', 'destructive', 'border', 'input', 'ring',
    'sidebar', 'sidebar-foreground', 'sidebar-primary', 'sidebar-primary-foreground',
    'sidebar-accent', 'sidebar-accent-foreground', 'sidebar-border', 'sidebar-ring',
  ];
  const defaultTheme = 'ice';
  const defaultThemeMeta = { id: 'ice', scheme: 'dark' };
  const defaultColors = {
    background: '#050810',
    foreground: '#cbd5e1',
    card: '#0a0f1a',
    'card-foreground': '#cbd5e1',
    popover: '#0a0f1a',
    'popover-foreground': '#cbd5e1',
    primary: '#38bdf8',
    'primary-foreground': '#050810',
    secondary: '#12303d',
    'secondary-foreground': '#67e8f9',
    muted: '#101b2c',
    'muted-foreground': '#a3b4ca',
    accent: '#143345',
    'accent-foreground': '#e0f2fe',
    destructive: '#ff8a9b',
    border: '#40536c',
    input: '#40536c',
    ring: '#38bdf8',
    sidebar: '#0a0f1a',
    'sidebar-foreground': '#cbd5e1',
    'sidebar-primary': '#38bdf8',
    'sidebar-primary-foreground': '#050810',
    'sidebar-accent': '#143345',
    'sidebar-accent-foreground': '#e0f2fe',
    'sidebar-border': '#40536c',
    'sidebar-ring': '#38bdf8',
  };
  const cacheVersion = 2;
  const cacheKey = `docside-palette:${registryUrl.href}`;
  const validColors = (colors) =>
    colors && typeof colors === 'object' && !Array.isArray(colors) &&
    Object.keys(colors).length === colorNames.length &&
    colorNames.every((name) => Object.hasOwn(colors, name) &&
      typeof colors[name] === 'string' && /^#[0-9a-f]{6}$/i.test(colors[name]));
  const stock = (id) => ({ id, scheme: id, palette: null });
  const paletteStyle = document.createElement('style');
  paletteStyle.media = 'screen';
  document.head.append(paletteStyle);
  const palettes = new Map();
  const setPalette = (theme, colors) => {
    // One synchronous update: no frame can observe a new scheme with an old palette.
    // Specificity beats the vendor's unlayered :root/.dark even before its link loads.
    paletteStyle.textContent = colors === null ? '' :
      `html:root, ::backdrop {${colorNames.map((name) => `--${name}: ${colors[name]};`).join('')}}`;
    root.classList.toggle('dark', theme.scheme === 'dark');
    root.dataset.theme = theme.id;
    root.dataset.colorScheme = theme.scheme;
  };
  const useLight = () => {
    setPalette(stock('light'), null);
    try {
      localStorage.removeItem(cacheKey);
    } catch {
      /* Storage is optional. */
    }
  };
  let savedPreference;
  try {
    savedPreference = localStorage.getItem('starlight-theme');
  } catch {
    /* A denied preference must not prevent the default theme or fresh colors. */
  }
  const initialPreference = savedPreference || defaultTheme;
  const initialId = initialPreference === 'auto'
    ? (system.matches ? 'dark' : 'light') : initialPreference;
  if (initialId === 'light' || initialId === 'dark') {
    // Stock schemes need no JSON snapshot to restore before the first paint.
    setPalette(stock(initialId), null);
  } else {
    let restored = false;
    try {
      const cached = JSON.parse(localStorage.getItem(cacheKey));
      if (cached?.version === cacheVersion && cached.id === initialId &&
          /^[a-z][a-z0-9-]*$/.test(cached.id) &&
          ['light', 'dark'].includes(cached.scheme) && validColors(cached.colors)) {
        setPalette(cached, cached.colors);
        restored = true;
      }
    } catch {
      /* Invalid, obsolete, or blocked snapshots never prevent fresh loading. */
    }
    if (!restored && initialId === defaultTheme) {
      // Paint the default ice palette synchronously on first visit before JSON loads.
      setPalette(defaultThemeMeta, defaultColors);
    }
  }
  let revision = 0;
  const loadPalette = (theme) => {
    if (theme.palette === null) return Promise.resolve(null);
    if (!palettes.has(theme.id)) {
      palettes.set(theme.id, fetch(new URL(theme.palette, registryUrl)).then(async (response) => {
        if (!response.ok) throw new Error(`${theme.id} palette: HTTP ${response.status}`);
        const colors = await response.json();
        if (!validColors(colors)) {
          throw new Error(`${theme.id} palette must define exactly the ${colorNames.length} semantic six-digit hex colors`);
        }
        return colors;
      }));
    }
    return palettes.get(theme.id);
  };

  const initialize = async () => {
    const response = await fetch(registryUrl);
    if (!response.ok) throw new Error(`Theme registry: HTTP ${response.status}`);
    const entries = await response.json();
    if (!Array.isArray(entries) || !entries.every((theme) =>
      theme && typeof theme === 'object' &&
      typeof theme.id === 'string' && /^[a-z][a-z0-9-]*$/.test(theme.id) && theme.id !== 'auto' &&
      typeof theme.label === 'string' && theme.label.trim().length > 0 &&
      ['light', 'dark'].includes(theme.scheme) &&
      (['light', 'dark'].includes(theme.id)
        ? theme.palette === null && theme.scheme === theme.id
        : typeof theme.palette === 'string' && theme.palette.trim().length > 0))) {
      throw new Error('Invalid theme registry');
    }
    const themes = new Map(entries.map((theme) => [theme.id, theme]));
    if (themes.size !== entries.length || !themes.has('light') || !themes.has('dark')) {
      throw new Error('Theme registry requires unique IDs and stock Light and Dark');
    }
    const fallbackPreference = themes.has(defaultTheme) ? defaultTheme : 'auto';
    const parse = (value) => value === 'auto' ? 'auto' : (themes.has(value) ? value : fallbackPreference);
    let preference = parse(savedPreference);
    const apply = async () => {
      const current = ++revision;
      const id = preference === 'auto' ? (system.matches ? 'dark' : 'light') : preference;
      const theme = themes.get(id);
      try {
        const colors = await loadPalette(theme);
        if (current !== revision) return;
        setPalette(theme, colors);
        try {
          localStorage.setItem(cacheKey, JSON.stringify({ version: cacheVersion, id, scheme: theme.scheme, colors }));
        } catch {
          /* Switching still works without a persistent pre-paint snapshot. */
        }
      } catch (error) {
        if (current !== revision) return;
        useLight();
        console.error(`Unable to load the ${id} palette; using light colors.`, error);
      }
    };
    void apply();
    system.addEventListener('change', () => {
      if (preference === 'auto') void apply();
    });
    await ready;
    const picker = document.getElementById('mode-picker');
    const select = document.getElementById('color-mode');
    if (!picker || !(select instanceof HTMLSelectElement)) return;
    const icon = picker.querySelector('svg path');
    const icons = {
      auto: 'M4 4h16v12H4z M1 20h22 M9 16v4m6-4v4',
      light:
        'M12 3V1m0 22v-2M3 12H1m22 0h-2M5.6 5.6 4.2 4.2m15.6 15.6-1.4-1.4m-12.8 0-1.4 1.4M19.8 4.2l-1.4 1.4M16 12a4 4 0 1 1-8 0 4 4 0 0 1 8 0',
      dark: 'M20.8 14.2A9 9 0 0 1 9.8 3.2 9 9 0 1 0 20.8 14.2Z',
    };
    for (const theme of entries) {
      const label = select.getAttribute(`data-label-${theme.id}`) || theme.label;
      select.add(new Option(label, theme.id), select.options.length - 1);
    }
    const updatePicker = () => {
      select.value = preference;
      icon?.setAttribute('d', icons[preference === 'auto' ? 'auto' : themes.get(preference).scheme]);
    };
    updatePicker();
    select.addEventListener('change', () => {
      preference = parse(select.value);
      void apply();
      updatePicker();
      try {
        localStorage.setItem('starlight-theme', preference);
      } catch {
        /* This page still honors changes when persistence is denied. */
      }
    });
    picker.hidden = false;
  };
  void initialize().catch((error) => {
    if (initialId === defaultTheme) setPalette(defaultThemeMeta, defaultColors);
    else if (initialId !== 'light' && initialId !== 'dark') useLight();
    console.error('Unable to load the theme registry.', error);
  });
})();
