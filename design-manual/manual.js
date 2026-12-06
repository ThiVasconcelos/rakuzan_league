// Renders the manual from the live CSS: values are read from tokens.css,
// never repeated here. Classic script (not a module) so index.html also
// works straight from file://.
(() => {
  const rootStyle = getComputedStyle(document.documentElement);
  const token = (name) => rootStyle.getPropertyValue(name).trim();

  // Sample teams for the demos — real team data lives in the database.
  const SAMPLE_TEAMS = {
    JDG: "#e86b8f",
    MKOI: "#2e6afe",
    GEN: "#b8892f",
    ACC: "#8e5bd6",
    KONO: "#1fa97a",
    MDP: "#e0b400",
  };

  // Contrast rules (README.md → Contrast rules). The team color rule and the
  // contrast math come from team-color.js, shared with the app.
  const MIN_TEXT = 4.5;
  const MIN_GRAPHIC = 3;
  const { contrast, foreground: teamForeground } = teamColor;

  const paintTag = (el, color) => {
    el.style.setProperty("--team", color);
    el.style.setProperty("--team-fg", teamForeground(color));
  };

  const el = (tag, className, text) => {
    const node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined) node.textContent = text;
    return node;
  };

  const words = (attr) => attr.split(" ").filter(Boolean);

  // Basketball: one drawing (the #ball template, same markup as the app's
  // component), cloned into every data-ball placeholder. The value picks the
  // size modifier: "sm", "lg" or none.
  const ballTemplate = document.querySelector("#ball");
  for (const slot of document.querySelectorAll("[data-ball]")) {
    const ball = ballTemplate.content.firstElementChild.cloneNode(true);
    if (slot.dataset.ball) ball.classList.add(`ball--${slot.dataset.ball}`);
    slot.replaceWith(ball);
  }

  const icon = (name) => {
    const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
    svg.setAttribute("class", "icon");
    svg.setAttribute("aria-hidden", "true");
    const use = document.createElementNS("http://www.w3.org/2000/svg", "use");
    use.setAttribute("href", `#i-${name}`);
    svg.append(use);
    return svg;
  };

  // Copies text; from file:// the clipboard API can be refused, so it falls
  // back to a selected textarea.
  const copyText = async (text) => {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch {
      const area = el("textarea");
      area.value = text;
      document.body.append(area);
      area.select();
      const ok = document.execCommand("copy");
      area.remove();
      return ok;
    }
  };
  const copyStatus = document.querySelector("#copy-status");

  // Swatches, each with a button that copies var(--token) — what a stylesheet pastes.
  for (const grid of document.querySelectorAll("[data-swatches]")) {
    for (const name of words(grid.dataset.swatches)) {
      const swatch = el("div", "swatch");
      const chip = el("span", "swatch__chip");
      chip.style.background = `var(${name})`;
      const text = el("div");
      text.append(el("div", "swatch__name", name), el("div", "swatch__value", token(name)));
      const copy = el("button", "btn btn--ghost btn--sm swatch__copy");
      copy.type = "button";
      copy.setAttribute("aria-label", `Copy var(${name})`);
      const label = el("span", "", "Copy");
      copy.append(icon("copy"), label);
      copy.addEventListener("click", async () => {
        const ok = await copyText(`var(${name})`);
        label.textContent = ok ? "Copied" : "Failed";
        copyStatus.textContent = ok ? `Copied var(${name})` : "Copy failed";
        setTimeout(() => (label.textContent = "Copy"), 1500);
      });
      swatch.append(chip, text, copy);
      grid.append(swatch);
    }
  }

  // Contrast tables: rows = foregrounds, columns = surfaces.
  for (const table of document.querySelectorAll("[data-contrast-fg]")) {
    const fgs = words(table.dataset.contrastFg);
    const bgs = words(table.dataset.contrastBg);
    // Control borders and meaningful graphics need 3:1, text 4.5:1.
    const graphics = words(table.dataset.contrastGraphics ?? "");
    const head = el("tr");
    head.append(el("th", "", "Foreground"));
    for (const bg of bgs) head.append(el("th", "", bg.replace("--color-", "")));
    table.createTHead().append(head);
    const body = table.createTBody();
    for (const fg of fgs) {
      const min = graphics.includes(fg) ? MIN_GRAPHIC : MIN_TEXT;
      const row = el("tr");
      row.append(el("th", "", fg));
      for (const bg of bgs) {
        const ratio = contrast(token(fg), token(bg));
        row.append(el("td", ratio < min ? "is-fail" : "", ratio.toFixed(2)));
      }
      body.append(row);
    }
  }

  // Type specimens: show the computed size / line-height / weight.
  for (const sample of document.querySelectorAll("[data-type]")) {
    const style = getComputedStyle(sample);
    const meta = el(
      "div",
      "specimen__meta",
      `${sample.dataset.type} · ${style.fontSize} / ${style.lineHeight} · ${style.fontWeight} ${style.fontStyle}`,
    );
    sample.before(meta);
  }

  // Spacing scale
  for (const list of document.querySelectorAll("[data-spaces]")) {
    for (const name of words(list.dataset.spaces)) {
      const row = el("div", "space-row");
      const bar = el("span", "space-row__bar");
      bar.style.width = `var(${name})`;
      row.append(el("code", "", name), el("span", "", token(name)), bar);
      list.append(row);
    }
  }

  // Team tags
  for (const tag of document.querySelectorAll("[data-team]")) {
    paintTag(tag, SAMPLE_TEAMS[tag.dataset.team]);
  }

  // Team color checker — the admin validation rule, live.
  const picker = document.querySelector("#team-color");
  if (picker) {
    const preview = document.querySelector("#team-color-tag");
    const output = document.querySelector("#team-color-result");
    const check = () => {
      const color = picker.value;
      const { foreground, tagText, page, ok } = teamColor.check(color);
      paintTag(preview, color);
      output.className = ok ? "verdict--pass" : "verdict--fail";
      output.textContent =
        `${ok ? "Accepted" : "Rejected"} — tag text ${foreground} at ${tagText.toFixed(2)}:1 ` +
        `(min ${teamColor.MIN_TAG_TEXT}), vs page ${page.toFixed(2)}:1 (min ${teamColor.MIN_PAGE}).`;
    };
    picker.addEventListener("input", check);
    check();
  }

  // Champion images from Data Dragon, one pinned version (README.md →
  // Imagery). On failure the placeholder stays visible.
  const DDRAGON = "https://ddragon.leagueoflegends.com/cdn";
  const DDRAGON_VERSION = "16.23.1";
  const loadImage = (img, src) => {
    img.addEventListener("error", () => img.remove(), { once: true });
    img.src = src;
  };
  for (const img of document.querySelectorAll("img[data-champion-icon]")) {
    loadImage(img, `${DDRAGON}/${DDRAGON_VERSION}/img/champion/${img.dataset.championIcon}.png`);
  }
  for (const img of document.querySelectorAll("img[data-champion-art]")) {
    loadImage(img, `${DDRAGON}/img/champion/loading/${img.dataset.championArt}_0.jpg`);
  }

  // Info tooltip (README.md → Info tooltip): the tip lives under <body>,
  // fixed and placed by script, so a card's transform never clips it; one
  // open at a time; hover (mouse), keyboard focus or a tap opens it; Esc, a
  // tap elsewhere or blur closes it. Mirrors web/src/players/useTip.tsx.
  let tipCount = 0;
  let closeTip = null;
  const attachTip = (trigger, words, { avoid = trigger, prefer = "below" } = {}) => {
    const tip = el("div", "info-tip");
    tip.id = `manual-tip-${++tipCount}`;
    tip.setAttribute("role", "tooltip");
    tip.hidden = true;
    if (typeof words === "string") tip.textContent = words;
    else tip.append(...words);
    document.body.append(tip);
    trigger.setAttribute("aria-describedby", tip.id);
    let pointer = "";
    let leaving;
    const place = () => {
      const keep = avoid.getBoundingClientRect();
      const at = trigger.getBoundingClientRect();
      const { offsetWidth: w, offsetHeight: h } = tip;
      const below = keep.bottom + 6;
      const above = keep.top - 6 - h;
      const fitsBelow = below + h <= innerHeight - 8;
      const fitsAbove = above >= 8;
      let top = prefer === "above" ? (fitsAbove || !fitsBelow ? above : below) : fitsBelow || !fitsAbove ? below : above;
      top = Math.min(Math.max(top, 8), innerHeight - h - 8);
      const left = Math.min(Math.max(at.left + at.width / 2 - w / 2, 8), document.documentElement.clientWidth - w - 8);
      tip.style.translate = `${Math.round(left)}px ${Math.round(top)}px`;
    };
    const hide = () => {
      clearTimeout(leaving);
      tip.hidden = true;
      trigger.removeAttribute("data-open");
      if (closeTip === hide) closeTip = null;
    };
    const show = () => {
      clearTimeout(leaving);
      if (closeTip && closeTip !== hide) closeTip();
      closeTip = hide;
      tip.hidden = false;
      trigger.setAttribute("data-open", "");
      place();
    };
    const leave = () => {
      clearTimeout(leaving);
      leaving = setTimeout(hide, 120);
    };
    trigger.addEventListener("pointerdown", (e) => (pointer = e.pointerType));
    trigger.addEventListener("pointerenter", (e) => e.pointerType === "mouse" && show());
    trigger.addEventListener("pointerleave", (e) => e.pointerType === "mouse" && leave());
    trigger.addEventListener("focus", () => trigger.matches(":focus-visible") && show());
    trigger.addEventListener("blur", hide);
    trigger.addEventListener("click", () => {
      const tapped = pointer !== "mouse";
      pointer = "";
      if (tapped && !tip.hidden) hide();
      else show();
    });
    tip.addEventListener("pointerenter", () => clearTimeout(leaving));
    tip.addEventListener("pointerleave", (e) => e.pointerType === "mouse" && leave());
    document.addEventListener("keydown", (e) => e.key === "Escape" && !tip.hidden && hide());
    document.addEventListener("pointerdown", (e) => !tip.hidden && !trigger.contains(e.target) && !tip.contains(e.target) && hide());
    addEventListener("scroll", () => !tip.hidden && place(), true);
  };
  // The small "i" beside a label; its accessible name asks what it is.
  const infoButton = (label, words, options) => {
    const button = el("button", "info");
    button.type = "button";
    button.setAttribute("aria-label", `What is ${label}?`);
    const mark = el("span", "", "i");
    mark.setAttribute("aria-hidden", "true");
    button.append(mark);
    attachTip(button, words, options);
    return button;
  };
  for (const demo of document.querySelectorAll("[data-info-demo]")) {
    demo.append(infoButton(demo.dataset.infoDemo, demo.dataset.infoWords));
  }

  // Radar chart — reference implementation for the app's component
  // (web/src/players/Radar.tsx; README.md → Data viz). One 1–99 scale for
  // both series: ranked = series 1 (circles), championship = series 2
  // (squares), by view, never by order. A null axis is a gap; a small
  // sample is a hollow marker; the focused series draws on top, the other
  // faint behind. The labels are buttons around the chart, each the trigger
  // of its axis's tip; an sr-only table carries every value.
  const SVG_NS = "http://www.w3.org/2000/svg";
  const R_W = 300;
  const R_H = 300;
  const RADIUS = 80;
  const LABEL_AT = RADIUS + 7;
  const RINGS = [0.25, 0.5, 0.75, 1];
  const SERIES_COLOR = { ranked: "--color-series-1", league: "--color-series-2" };
  const VIEW_NAME = { ranked: "Ranked", league: "Championship" };

  const svgEl = (tag, attrs = {}) => {
    const node = document.createElementNS(SVG_NS, tag);
    for (const [key, value] of Object.entries(attrs)) node.setAttribute(key, value);
    return node;
  };

  // Words from web/src/locales/players.en.json, for the English manual.
  const AXES = ["fighting", "damage", "survival", "farming", "gold", "vision", "earlyGame", "precision", "evasion"];
  const AXIS_NAMES = {
    fighting: "Fighting",
    damage: "Damage",
    survival: "Survival",
    farming: "Farming",
    gold: "Gold",
    vision: "Vision",
    earlyGame: "Early game",
    precision: "Precision",
    evasion: "Evasion",
  };
  const AXIS_TIPS = {
    fighting: "How much you take part in your team's kills. 99 = pro-level kill participation.",
    damage: "Damage to champions per minute and your share of the team's. Fixed scale: 60 = typical, 99 = top of solo queue.",
    survival: "How rarely you die and how little of the game you spend dead. Fixed scale.",
    farming: "Minions and monsters per minute, adjusted for game length, on your role's scale (a jungler at 7.5 equals a bot at 9.5). Support: does not apply.",
    gold: "Gold earned per minute. Fixed scale: 99 = top of solo queue.",
    vision: "Vision score per minute, control wards placed and wards cleared. Fixed scale: 99 = pro-level vision.",
    earlyGame: "CS at 10 minutes, your biggest CS lead over your lane opponent, and how often you leave lane ahead.",
    precision: "Skillshots that hit enemy champions, per minute. Only hits count, never abilities cast; a game with no hit (a champion with no skillshot to land) is left out.",
    evasion: "Enemy skillshots you dodged per minute, close calls included.",
  };
  // Each axis's kind (web/src/players/api.ts, AXIS_KIND).
  const AXIS_KIND = {
    fighting: "league",
    damage: "standard",
    survival: "standard",
    farming: "standard",
    gold: "standard",
    vision: "standard",
    earlyGame: "league",
    precision: "league",
    evasion: "league",
  };
  const KIND = {
    standard: "Standard axis, 1 to 99 on a fixed scale, the same for everyone: 30 = floor, 60 = typical, 99 = excellence.",
    league: "League axis, 1 to 99: the floor comes from the games the league plays in, and 99 only at the excellence target.",
  };
  const MISSING = {
    not_enough_games: "not enough data",
    few_skillshots: "no skillshot hit in these games",
    no_data: "no data (typed games don't have this stat)",
    not_applicable: "does not apply at this position",
  };
  const METRIC = {
    killParticipation: "{} kill participation",
    takedownsPerMin: "{} kills + assists/min",
    damagePerMin: "{} damage/min",
    damageShare: "{} of team damage",
    deathsPerMin: "{} deaths/min",
    deadShare: "{} of the game dead",
    csPerMin: "{} CS/min",
    goldPerMin: "{} gold/min",
    visionPerMin: "{} vision/min",
    controlWardsPerMin: "{} control wards/min",
    wardsKilledPerMin: "{} wards cleared/min",
    csAt10: "{} CS at 10",
    maxCsLead: "{} biggest CS lead",
    laningLead: "{} of games ahead in lane",
    skillshotsHitPerMin: "{} hits/min",
    skillshotsDodgedPerMin: "{} dodges/min",
    quickDodgesPerMin: "{} close dodges/min",
  };
  // A real value as the API sends it (web/src/players/card.ts, formatValue).
  const formatValue = (v, unit) => {
    if (unit === "percent") return `${v.toLocaleString("en", { maximumFractionDigits: 1 })}%`;
    if (unit === "seconds") {
      const min = Math.abs(v) >= 60;
      return (min ? v / 60 : v).toLocaleString("en", { style: "unit", unit: min ? "minute" : "second", unitDisplay: "short", maximumFractionDigits: min ? 1 : 0 });
    }
    const size = Math.abs(v);
    if (size > 0 && size < 0.1) return v.toLocaleString("en", { maximumSignificantDigits: 2 });
    return v.toLocaleString("en", { maximumFractionDigits: unit === "ratio" || size < 10 ? 2 : size < 100 ? 1 : 0 });
  };
  const metricText = (m) => (METRIC[m.key] ?? "{}").replace("{}", formatValue(m.value, m.unit));
  const plural = (n, word) => `${n} ${word}${n === 1 ? "" : "s"}`;

  // Labels that would overlap move apart (web/src/players/Radar.tsx,
  // spread): from the top down, a label that would cover one above it
  // beside it moves down below it; the radar grows by what passes the
  // chart's bottom. Layout boxes, so the card's flip and tilt never skew
  // them.
  const spreadLabels = (radar, chart) => {
    const boxes = [...chart.querySelectorAll(".radar__label")]
      .map((node) => {
        const left = node.offsetLeft + Number(node.dataset.anchorX) * node.offsetWidth;
        const top = node.offsetTop + Number(node.dataset.anchorY) * node.offsetHeight;
        return { node, left, right: left + node.offsetWidth, height: node.offsetHeight, natural: top, top };
      })
      .sort((a, b) => a.natural - b.natural);
    let bottom = chart.clientHeight;
    boxes.forEach((box, i) => {
      for (const above of boxes.slice(0, i)) {
        if (above.left < box.right && box.left < above.right) box.top = Math.max(box.top, above.top + above.height + 2);
      }
      box.node.style.setProperty("--nudge", `${box.top - box.natural}px`);
      bottom = Math.max(bottom, box.top + box.height);
    });
    radar.style.setProperty("--spill", `${bottom - chart.clientHeight}px`);
  };

  // series: [{view, values: [AxisValue | null] in AXES order, missing}].
  const renderRadar = (box, series, focus) => {
    box.replaceChildren();
    const n = AXES.length;
    const angle = (i) => -Math.PI / 2 + (i * 2 * Math.PI) / n;
    const at = (i, r) => [Math.cos(angle(i)) * r, Math.sin(angle(i)) * r];
    const points = (pairs) => pairs.map((p) => p.map((v) => v.toFixed(1)).join(",")).join(" ");

    const legend = el("ul", "legend");
    for (const s of series) {
      const item = el("li", `legend__item${s.view === "league" ? " legend__item--square" : ""}`, VIEW_NAME[s.view]);
      item.style.setProperty("--series", `var(${SERIES_COLOR[s.view]})`);
      legend.append(item);
    }
    if (series.some((s) => s.values.some((v) => v?.small))) legend.append(el("li", "legend__item legend__item--hollow", "small sample"));

    const chart = el("div", "radar__chart");
    const svg = svgEl("svg", { viewBox: `${-R_W / 2} ${-R_H / 2} ${R_W} ${R_H}`, "aria-hidden": "true" });
    for (const ring of RINGS) svg.append(svgEl("polygon", { class: "radar__grid", points: points(AXES.map((_, i) => at(i, RADIUS * ring))) }));
    AXES.forEach((_, i) => {
      const [x, y] = at(i, RADIUS);
      svg.append(svgEl("line", { class: "radar__grid", x1: 0, y1: 0, x2: x.toFixed(1), y2: y.toFixed(1) }));
    });
    for (const s of [...series].sort((a, b) => Number(a.view === focus) - Number(b.view === focus))) {
      const group = svgEl("g", {
        class: s.view === focus ? "radar__series" : "radar__series radar__series--back",
        style: `--i: ${s.view === "ranked" ? 0 : 1}; --series: var(${SERIES_COLOR[s.view]})`,
      });
      const known = s.values.flatMap((v, i) => (v ? [{ i, v, xy: at(i, (RADIUS * v.score) / 100) }] : []));
      if (known.length >= 3) group.append(svgEl("polygon", { class: "radar__area", points: points(known.map((k) => k.xy)) }));
      for (const { i, xy } of known) {
        const next = s.values[(i + 1) % n];
        if (!next) continue; // the outline breaks at a gap
        const [x2, y2] = at((i + 1) % n, (RADIUS * next.score) / 100);
        group.append(svgEl("line", { class: "radar__edge", x1: xy[0].toFixed(1), y1: xy[1].toFixed(1), x2: x2.toFixed(1), y2: y2.toFixed(1) }));
      }
      for (const { v, xy: [x, y] } of known) {
        const cls = v.small ? "radar__point radar__point--small" : "radar__point";
        group.append(
          s.view === "ranked"
            ? svgEl("circle", { class: cls, cx: x.toFixed(1), cy: y.toFixed(1), r: 4 })
            : svgEl("rect", { class: cls, x: (x - 4).toFixed(1), y: (y - 4).toFixed(1), width: 8, height: 8 }),
        );
      }
      svg.append(group);
    }
    chart.append(svg);

    const reading = (s, i) => {
      const v = s.values[i];
      if (!v) return `${VIEW_NAME[s.view]}: ${MISSING[s.missing?.[AXES[i]] ?? "not_enough_games"]}`;
      return AXIS_KIND[AXES[i]] === "standard" && v.metrics[0] ? `${VIEW_NAME[s.view]} ${v.score}, ${metricText(v.metrics[0])}` : `${VIEW_NAME[s.view]} ${v.score}`;
    };
    AXES.forEach((axis, i) => {
      const name = AXIS_NAMES[axis];
      const focused = series.find((s) => s.view === focus)?.values[i] ?? null;
      const [x, y] = at(i, LABEL_AT);
      const cos = Math.cos(angle(i));
      const sin = Math.sin(angle(i));
      const side = cos > 0.3 ? "start" : cos < -0.3 ? "end" : "center";
      const anchorX = side === "start" ? 0 : side === "end" ? -1 : -0.5;
      const anchorY = sin > 0.6 ? 0 : sin < -0.6 ? -1 : -0.5;
      const left = ((x + R_W / 2) / R_W) * 100;
      const label = el("button", "radar__label");
      label.type = "button";
      label.dataset.side = side;
      label.dataset.anchorX = String(anchorX);
      label.dataset.anchorY = String(anchorY);
      label.style.left = `${left}%`;
      label.style.top = `${((y + R_H / 2) / R_H) * 100}%`;
      // The room to the radar's edge (100cqw), the chart centered in it.
      const toRight = `calc(50cqw + ${(50 - left).toFixed(2)}%)`;
      const toLeft = `calc(50cqw + ${(left - 50).toFixed(2)}%)`;
      label.style.maxWidth = side === "start" ? toRight : side === "end" ? toLeft : `calc(2 * min(${toLeft}, ${toRight}))`;
      label.style.setProperty("--anchor-x", `${anchorX * 100}%`);
      label.style.setProperty("--anchor-y", `${anchorY * 100}%`);
      label.setAttribute("aria-label", `${name}: ${series.map((s) => reading(s, i)).join("; ")}`);
      const score = el("span", "radar__label-score", focused ? String(focused.score) : "—");
      if (!focused) score.dataset.missing = "";
      label.append(el("span", "radar__label-name", name), score);
      if (AXIS_KIND[axis] === "standard" && focused?.metrics[0]) {
        // A unit like "deaths/min" may wrap after its slash on a narrow card.
        const value = el("span", "radar__label-value");
        metricText(focused.metrics[0])
          .split("/")
          .forEach((part, i, all) => value.append(i < all.length - 1 ? `${part}/` : part, ...(i < all.length - 1 ? [el("wbr")] : [])));
        label.append(value);
      }
      const words = [el("strong", "", name), ` ${AXIS_TIPS[axis]} ${KIND[AXIS_KIND[axis]]}`];
      for (const s of series) {
        const v = s.values[i];
        const line = el(
          "span",
          "info-tip__line",
          v
            ? `${VIEW_NAME[s.view]} ${v.score}: ${v.metrics.map((m) => `${metricText(m)} (${m.score})`).join(" · ")} · ${plural(v.games, "game")}${v.small ? " (small sample)" : ""}`
            : reading(s, i),
        );
        line.dataset.series = s.view;
        words.push(line);
      }
      attachTip(label, words);
      chart.append(label);
    });

    // Table twin for screen readers, in an sr-only box: a table never
    // shrinks to 1px, and its width would widen the card's scroller.
    const twin = el("div", "sr-only");
    const table = el("table");
    twin.append(table);
    const head = el("tr");
    head.append(el("th", "", "Attribute"), ...series.map((s) => el("th", "", VIEW_NAME[s.view])));
    table.append(el("caption", "", "Attributes from 1 to 99 per axis"), head);
    AXES.forEach((axis, i) => {
      const row = el("tr");
      row.append(el("th", "", AXIS_NAMES[axis]), ...series.map((s) => el("td", "", String(s.values[i]?.score ?? "not enough data"))));
      table.append(row);
    });
    box.append(legend, chart, twin);
    const observer = new ResizeObserver(() => spreadLabels(box, chart));
    observer.observe(chart);
    for (const label of chart.querySelectorAll(".radar__label")) observer.observe(label);
  };

  // Player cards, mini cards, the players grid, the player page and the
  // details panel, rendered from data/players.js (real cards: the JSON of
  // GET /api/players/{id}/card v2, and one player's details) — never from
  // values written into the page. Mirrors the app's PlayerCard, MiniCard,
  // players pages and DetailsPanel, in English.
  const PLAYERS = window.MANUAL_PLAYERS ?? [];
  const DETAILS = window.MANUAL_DETAILS ?? null;
  const LANE = { top: "Top", jungle: "Jungle", mid: "Mid", bot: "Bot", support: "Support" };
  const QUEUE = { solo: "Solo/Duo", flex: "Flex" };
  const APEX = ["MASTER", "GRANDMASTER", "CHALLENGER"];
  const decimal = (v, digits) =>
    v === null ? "—" : v.toLocaleString("en", { minimumFractionDigits: digits === 1 ? 1 : 0, maximumFractionDigits: digits });
  const percent = (v) => (v === null ? "—" : `${decimal(v, 1)}%`);
  const tierName = (tier) => tier.charAt(0) + tier.slice(1).toLowerCase();
  const rankText = (rank) =>
    rank ? `${tierName(rank.tier)}${APEX.includes(rank.tier) ? "" : ` ${rank.division}`} · ${rank.lp} LP` : "Unranked";
  const cardRank = (card) => `${rankText(card.rank)}${card.queue === "flex" ? " · Flex" : ""}`;
  const OVERALL_TIP = "Championship games only: your averages at your position, weighed against the league's players there. 55 = the lowest level at the position in the league, 99 = excellence. Provisional until 6 games.";
  const OVERALL_CAPTION = "Computed only from Rakuzan League games. Not a Riot ranking or MMR.";
  const overallStatus = (o) => {
    const lane = LANE[o.position] ?? "";
    switch (o.status) {
      case "no_games":
        return "The Rakuzan rating comes after your first championship games.";
      case "few_games":
        return `${plural(o.games, "championship game")} as ${lane}: the Rakuzan rating shows from 3.`;
      case "few_peers":
        return `The Rakuzan rating shows once 3 players at the position have 3 games (${o.peers} so far).`;
      case "provisional":
        return `Provisional: ${plural(o.games, "game")} as ${lane}, weighed against ${o.peers} players there; settled from 6.`;
      default:
        return `${plural(o.games, "game")} as ${lane}, weighed against ${o.peers} players there.`;
    }
  };
  const STAT_TIPS = {
    KDA: "(Kills + assists) ÷ deaths, summed over the card's ranked games; with 0 deaths, divided by 1.",
    "CS/min": "Minions and monsters per minute: total CS ÷ total minutes of the card's ranked games.",
    "Win rate": "Wins in the card's queue this season, from Riot's official rank; without a rank, from the stored games.",
  };

  const paintTeam = (node, team) => {
    if (!team) return;
    node.style.setProperty("--team", team.color);
    node.style.setProperty("--team-fg", team.textColor);
  };
  const teamTag = (team, className = "tag") => {
    const tag = el("span", className, team.tag);
    paintTeam(tag, team);
    tag.setAttribute("aria-hidden", "true");
    return tag;
  };
  const championImg = (path) => {
    const img = el("img");
    img.alt = "";
    loadImage(img, path);
    return img;
  };
  const art = (id) => `${DDRAGON}/img/champion/loading/${id}_0.jpg`;
  const championIcon = (id) => `${DDRAGON}/${DDRAGON_VERSION}/img/champion/${id}.png`;
  const silhouette = (className) => {
    const svg = svgEl("svg", { class: className, viewBox: "0 0 100 100", "aria-hidden": "true" });
    svg.append(svgEl("circle", { cx: 50, cy: 36, r: 17 }), svgEl("path", { d: "M16 100c0-22 15-36 34-36s34 14 34 36Z" }));
    return svg;
  };
  const statList = (stats, className, explain) => {
    const dl = el("dl", className);
    for (const [label, value] of [
      ["KDA", decimal(stats.kda, 2)],
      ["CS/min", decimal(stats.csPerMin, 1)],
      ["Win rate", percent(stats.winRate)],
    ]) {
      const row = el("div");
      const dt = el("dt", "", label);
      if (explain) dt.append(infoButton(label, STAT_TIPS[label], { avoid: row, prefer: "above" }));
      row.append(dt, el("dd", "", value));
      dl.append(row);
    }
    return dl;
  };
  const championList = (champions) => {
    const list = el("ul", "champ-list");
    for (const c of champions) {
      const iconBox = el("span", "champ-row__icon");
      const initials = el("span", "", c.name.slice(0, 2));
      initials.setAttribute("aria-hidden", "true");
      iconBox.append(initials, championImg(championIcon(c.id)));
      const name = el("span");
      name.append(el("span", "champ-row__name", c.name), el("span", "champ-row__games", plural(c.games, "game")));
      const rate = el("span", "champ-row__stat", percent(c.winRate));
      rate.append(el("small", "", "win rate"));
      const kda = el("span", "champ-row__stat", decimal(c.kda, 2));
      kda.append(el("small", "", "KDA"));
      const row = el("li", "champ-row");
      row.append(iconBox, name, rate, kda);
      list.append(row);
    }
    return list;
  };
  const highlightText = (h) =>
    h.kind === "axis"
      ? `Standout ${AXIS_NAMES[h.axis]} · ${h.value} (${VIEW_NAME[h.view]})`
      : h.kind === "champion"
        ? `${percent(h.winRate)} win rate on ${h.champion.name} over ${plural(h.games, "game")}`
        : plural(h.count, "pentakill");
  const highlightList = (highlights) => {
    const list = el("ul", "highlights");
    for (const h of highlights) list.append(el("li", "chip chip--accent", highlightText(h)));
    return list;
  };

  // The Nota Rakuzan in a card's corner: the value or a muted "–".
  const overallCorner = (overall) => {
    const box = el("div", "overall");
    if (overall.value === null) box.dataset.waiting = "";
    const label = el("span", "overall__label", "Rakuzan rating");
    label.append(infoButton("Rakuzan rating", `${OVERALL_TIP} ${overallStatus(overall)} ${OVERALL_CAPTION}`, { avoid: box }));
    box.append(el("span", "overall__value", overall.value === null ? "–" : String(overall.value)), label);
    if (overall.status === "provisional") box.append(el("span", "overall__tag", "Provisional"));
    if (overall.value === null) box.append(el("span", "sr-only", overallStatus(overall)));
    return box;
  };

  // The mini card's radar: the shape alone in the series' color (the series
  // the big card focuses first), named by its three strongest axes.
  const miniRadar = (card) => {
    const view = ["ranked", "league"].find((v) => card.axes[v] && AXES.some((a) => card.axes[v].values[a]));
    if (!view) return null;
    const scores = AXES.map((a) => card.axes[view].values[a]?.score ?? null);
    const n = scores.length;
    const r = 20;
    const at = (i, radius) => {
      const angle = -Math.PI / 2 + (i * 2 * Math.PI) / n;
      return `${(Math.cos(angle) * radius).toFixed(1)},${(Math.sin(angle) * radius).toFixed(1)}`;
    };
    const strongest = scores
      .map((score, i) => ({ axis: AXES[i], score }))
      .filter((a) => a.score !== null)
      .sort((a, b) => b.score - a.score)
      .slice(0, 3)
      .map((a) => `${AXIS_NAMES[a.axis]} ${a.score}`)
      .join(", ");
    const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
    svg.setAttribute("class", "mini-radar");
    svg.setAttribute("viewBox", `${-r - 2} ${-r - 2} ${2 * r + 4} ${2 * r + 4}`);
    svg.setAttribute("role", "img");
    svg.setAttribute("aria-label", `Strong in ${strongest}`);
    svg.style.setProperty("--series", `var(${view === "ranked" ? "--color-series-1" : "--color-series-2"})`);
    const title = document.createElementNS("http://www.w3.org/2000/svg", "title");
    title.textContent = `Strong in ${strongest}`;
    const ring = document.createElementNS("http://www.w3.org/2000/svg", "polygon");
    ring.setAttribute("class", "mini-radar__ring");
    ring.setAttribute("points", scores.map((_, i) => at(i, r)).join(" "));
    svg.append(title, ring);
    const known = scores.flatMap((s, i) => (s === null ? [] : [at(i, (r * s) / 100)]));
    if (known.length >= 3) {
      const shape = document.createElementNS("http://www.w3.org/2000/svg", "polygon");
      shape.setAttribute("class", "mini-radar__shape");
      shape.setAttribute("points", known.join(" "));
      svg.append(shape);
    }
    return svg;
  };

  const playerCard = (card) => {
    const { player, overall } = card;
    const linked = card.status !== "no_riot_account";
    const series = ["ranked", "league"].flatMap((view) => {
      const s = card.axes[view];
      if (!s || !AXES.some((a) => s.values[a])) return [];
      return [{ view, values: AXES.map((a) => s.values[a]), missing: s.missing, games: s.games, position: s.position }];
    });
    const article = el("article", "player-card");
    article.setAttribute("aria-label", player.nickname);
    paintTeam(article, player.team);

    const front = el("div", "player-card__tilt");
    const media = el("div", "player-card__art");
    if (card.mainChampion) {
      const initial = el("span", "player-card__art-initial", player.nickname.slice(0, 1));
      initial.setAttribute("aria-hidden", "true");
      media.append(initial, championImg(art(card.mainChampion.id)), el("span", "player-card__art-caption", `Main · ${card.mainChampion.name}`));
    } else {
      media.append(silhouette("player-card__silhouette"));
    }
    const corner = el("div", "player-card__corner");
    corner.append(overallCorner(overall));
    const side = el("div", "player-card__side");
    side.append(player.team ? teamTag(player.team, "tag player-card__team") : el("span", "chip chip--accent player-card__team", "Free agent"));
    if (player.position) side.append(el("span", "player-card__position", LANE[player.position]));
    media.append(corner, side);
    const who = el("div");
    const meta = el("p", "player-card__meta", linked ? player.riotId ?? "" : "No Riot account linked");
    if (linked) meta.append(el("span", "chip", cardRank(card)));
    who.append(el("p", "player-card__name", player.nickname), meta);

    // The body: the radar head (the games; the view's line in its tip), the
    // series switch or its note, and the radar — nothing scrolls.
    const body = el("div", "player-card__body");
    body.setAttribute("role", "group");
    body.setAttribute("aria-label", "Performance");
    const head = el("div", "player-card__head");
    const title = el("span", "player-card__head-title", "Performance");
    const games = el("span", "t-caption text-muted");
    head.append(title, games);
    const radar = el("div", "radar");
    let focus = series[0]?.view ?? "ranked";
    const draw = () => {
      const s = series.find((x) => x.view === focus);
      games.textContent = s ? (focus === "ranked" ? `${QUEUE[card.queue]} · ${plural(s.games, "game")}` : `Championship · ${plural(s.games, "game")}`) : "";
      if (series.length) renderRadar(radar, series, focus);
      title.replaceChildren("Performance");
      if (s)
        title.append(
          infoButton(
            "Performance",
            focus === "ranked"
              ? `Median of your ${plural(s.games, "ranked game")} as ${LANE[s.position] ?? "any position"}; with few games it leans toward 60. Fixed references, never compared with league players.${card.queue === "flex" ? " Flex uses the Solo/Duo references." : ""}`
              : `Average of your ${plural(s.games, "championship game")} as ${LANE[s.position] ?? "any position"}; with few games it leans toward the league's average there.`,
            { avoid: head },
          ),
        );
    };
    body.append(head);
    if (series.length > 1) {
      const views = el("div", "segmented");
      views.setAttribute("role", "group");
      views.setAttribute("aria-label", "Series");
      for (const s of series) {
        const option = el("button", "segmented__option", VIEW_NAME[s.view]);
        option.type = "button";
        option.setAttribute("aria-pressed", String(s.view === focus));
        option.addEventListener("click", () => {
          focus = s.view;
          for (const o of views.children) o.setAttribute("aria-pressed", String(o === option));
          draw();
        });
        views.append(option);
      }
      body.append(views);
    } else if (linked && !card.axes.league) {
      body.append(el("p", "player-card__note", "No championship games: ranked only."));
    }
    if (series.length) body.append(radar);
    else body.append(el("p", "player-card__note player-card__note--fill", linked ? "Not enough data: attributes show from 15 ranked games." : "Attributes come from a linked Riot account."));
    draw();
    radar.toggleAttribute("data-shown", true); // on the face: drawn at once

    const foot = el("div", "player-card__foot");
    if (linked) foot.append(statList(card.stats, "player-card__stats", true));
    const more = el("a", "btn btn--ghost btn--sm", "More details");
    more.href = "#details-panel";
    foot.append(more);

    front.append(media, who, body, foot);
    article.append(front);
    return article;
  };

  const miniCard = (card) => {
    const { player, overall } = card;
    const link = el("a", "mini-card");
    link.href = "#player-page";
    paintTeam(link, player.team);
    const media = el("div", "mini-card__art");
    media.append(card.mainChampion ? championImg(art(card.mainChampion.id)) : silhouette("mini-card__silhouette"));
    const nota = el("span", "mini-card__overall", overall.value === null ? "–" : String(overall.value));
    nota.setAttribute("aria-hidden", "true");
    if (overall.value === null) nota.dataset.waiting = "";
    media.append(nota, player.team ? teamTag(player.team, "tag mini-card__team") : el("span", "chip chip--accent mini-card__team", "Free agent"));
    const body = el("div", "mini-card__body");
    const title = el("span", "mini-card__title");
    title.append(el("span", "mini-card__name", player.nickname));
    const radar = miniRadar(card);
    if (radar) title.append(radar);
    body.append(
      title,
      el("span", "sr-only", overall.value === null ? "Rakuzan rating not out yet" : `Rakuzan rating ${overall.value}`),
      el("span", "mini-card__position", LANE[player.position] ?? "Position to be set"),
    );
    if (card.status === "no_riot_account") body.append(el("span", "mini-card__note", "No Riot account linked"));
    else body.append(el("span", "chip", cardRank(card)), statList(card.stats, "mini-card__stats", false));
    link.append(media, body);
    return link;
  };
  const miniCards = (cards) =>
    cards.map((card) => {
      const item = el("li");
      item.append(miniCard(card));
      return item;
    });

  for (const row of document.querySelectorAll("[data-player-cards]")) {
    row.append(...PLAYERS.filter((c) => c.status !== "no_riot_account").map(playerCard));
  }
  for (const list of document.querySelectorAll("[data-mini-cards]")) list.append(...miniCards(PLAYERS));

  // One team group: the team of the first card, with its players.
  for (const group of document.querySelectorAll("[data-players-group]")) {
    const team = PLAYERS.find((c) => c.player.team)?.player.team;
    if (!team) continue;
    const members = PLAYERS.filter((c) => c.player.team?.id === team.id);
    paintTeam(group, team);
    group.id = team.tag.toLowerCase();
    group.querySelector(".players-group__head").prepend(teamTag(team, "tag tag--lg"));
    group.querySelector(".players-group__title").textContent = team.name;
    group.querySelector(".players-group__meta").textContent = plural(members.length, "player");
    group.querySelector(".players-grid").append(...miniCards(members));
  }

  // The player page: a full card with team mates on both sides, so the pager
  // shows previous and next; its details beside it.
  const teamMates = (card) => PLAYERS.filter((c) => c.player.team?.id === card.player.team?.id);
  const pageCard =
    PLAYERS.find((c) => {
      const i = teamMates(c).indexOf(c);
      return c.status === "ok" && i > 0 && i < teamMates(c).length - 1;
    }) ?? PLAYERS.find((c) => c.status === "ok");
  for (const back of document.querySelectorAll("[data-back]")) {
    const team = pageCard?.player.team;
    if (!team) continue;
    back.setAttribute("aria-label", `Back to ${team.name}`);
    back.querySelector(".hide-below-md").textContent = `Back to ${team.name}`;
    back.querySelector(".hide-md-up").textContent = team.name;
  }
  for (const layout of document.querySelectorAll("[data-player-page]")) {
    const card = pageCard;
    if (!card) continue;
    const { player, overall } = card;
    layout.querySelector(".player-layout__stage").prepend(playerCard(card));
    const details = layout.querySelector(".player-details");
    details.querySelector(".player-details__name").textContent = player.nickname;
    details.querySelector(".player-details__riot").textContent = player.riotId ?? "";
    const team = details.querySelector(".team-link");
    team.prepend(teamTag(player.team));
    team.querySelector(".team-link__name").textContent = player.team.name;
    const nota = details.querySelector("[data-overall]");
    nota.querySelector(".player-details__title").append(infoButton("Rakuzan rating", OVERALL_TIP));
    const line = nota.querySelector(".overall-line");
    if (overall.value === null) line.dataset.waiting = "";
    line.querySelector(".overall-line__value").textContent = overall.value === null ? "–" : String(overall.value);
    line.querySelector(".overall-line__text").textContent = overallStatus(overall);
    details.querySelector("[data-rank-queue]").textContent = QUEUE[card.queue];
    details.querySelector(".player-ranks__rank").textContent = rankText(card.rank);
    details.querySelector(".player-ranks__record").textContent =
      `${card.rank.wins}W ${card.rank.losses}L · ${percent((100 * card.rank.wins) / (card.rank.wins + card.rank.losses))} win rate`;
    details.querySelector("[data-champions]").append(championList(card.topChampions));
    details.querySelector("[data-highlights]").append(highlightList(card.highlights));
    details.querySelector("[data-note]").textContent =
      `Card built from ${card.games} ${QUEUE[card.queue]} ranked games. Attributes use fixed references (benchmark ${card.axes.benchmark}), never compared with league players.`;
  }

  // The details panel ("Mais detalhes"), shown in place: its summary, the
  // stat groups (README.md → Stat group), the timeline note and the game
  // list (Game list). A stat's label here is its key in words; the app's
  // come from its locale.
  const GROUP_NAMES = {
    combat: "Combat",
    damage: "Damage",
    survival: "Survival",
    team: "Team and support",
    farm: "Farm and gold",
    vision: "Vision",
    objectives: "Objectives",
    early: "Early game",
  };
  const ACRONYMS = { Kda: "KDA", Cc: "CC", Cs: "CS", Q: "Q", W: "W", E: "E", R: "R" };
  const statLabel = (key) =>
    key
      .replace(/([A-Z])/g, " $1")
      .replace(/^./, (c) => c.toUpperCase())
      .split(" ")
      .map((w) => ACRONYMS[w] ?? w)
      .join(" ");
  const AGG = {
    median: "Median of your games.",
    mean: "Average per game.",
    rate: "Share of your games.",
    ratio: "Ratio of your games' totals.",
  };
  for (const panel of document.querySelectorAll("[data-details-panel]")) {
    if (!DETAILS) continue;
    const { details: d, games } = DETAILS;
    const body = panel.querySelector(".details-panel__body");
    body.append(
      el(
        "p",
        "details-panel__summary",
        `Median of your ${d.games} ${QUEUE[d.queue]} games as ${LANE[d.position] ?? "any position"}, beside the position's typical value in the reference games (benchmark ${d.benchmark}).`,
      ),
    );
    d.groups.forEach((g, gi) => {
      const section = el("section", "stat-group");
      const h = el("h4", "stat-group__head");
      const toggle = el("button", "stat-group__toggle");
      toggle.type = "button";
      toggle.append(icon("chevron-right"), GROUP_NAMES[g.key] ?? g.key, el("span", "stat-group__count", plural(g.stats.length, "number")));
      const grid = el("dl", "stat-grid");
      grid.id = `manual-group-${g.key}`;
      toggle.setAttribute("aria-controls", grid.id);
      const open = (o) => {
        toggle.setAttribute("aria-expanded", String(o));
        section.toggleAttribute("data-open", o);
        grid.hidden = !o;
      };
      open(gi < 2);
      toggle.addEventListener("click", () => open(grid.hidden));
      h.append(toggle);
      for (const s of g.stats) {
        const cell = el("div", "stat");
        const label = statLabel(s.key);
        const unit = (v) => `${formatValue(v, s.unit)}${s.unit === "perMin" ? "/min" : ""}`;
        const reference = s.reference === null ? null : s.agg === "total" ? `${formatValue(s.reference, "count")}/game` : unit(s.reference);
        const agg = s.agg === "total" ? `Total over your games (${formatValue(s.perGame ?? 0, "count")} per game).` : AGG[s.agg];
        const dt = el("dt", "stat__label", label);
        dt.append(
          infoButton(label, `${agg} Over ${plural(s.games, "game")}.${reference ? ` The position's typical value in the reference games: ${reference}.` : ""}${s.axis ? ` Feeds the radar's ${AXIS_NAMES[s.axis]} axis.` : ""}`, { avoid: cell }),
        );
        const value = el("dd", "stat__value", unit(s.value));
        if (s.agg === "total" && s.perGame !== null) value.append(el("span", "stat__per-game", `${formatValue(s.perGame, "count")}/game`));
        cell.append(dt, value);
        // The reference bar (Role views): the value as a fill from 0, the
        // reference as a tick, on a scale to 1.25 × the larger of the two.
        const compared = s.agg === "total" ? s.perGame : s.value;
        if (s.reference !== null && compared !== null) {
          const top = Math.max(compared, s.reference, 0) * 1.25 || 1;
          const at = (v) => `${(Math.min(Math.max(v / top, 0), 1) * 100).toFixed(1)}%`;
          const bar = el("span", "ref-bar");
          bar.setAttribute("aria-hidden", "true");
          bar.style.setProperty("--value", at(compared));
          bar.style.setProperty("--at", at(s.reference));
          bar.append(el("span", "ref-bar__fill"), el("span", "ref-bar__tick"));
          const dd = el("dd");
          dd.append(bar);
          cell.append(dd);
        }
        if (reference) cell.append(el("dd", "stat__ref", `typical ${reference}`));
        grid.append(cell);
      }
      section.append(h, grid);
      body.append(section);
    });
    const timeline = el("section", "details-panel__section");
    timeline.append(
      el("h4", "details-panel__title", "Timeline"),
      el("p", "details-panel__note", d.timeline ? `From ${plural(d.timeline.games, "game")} with a Riot timeline.` : "No timeline yet: it comes from your latest 10 ranked games, once Riot data collection reaches them."),
    );
    const list = el("section", "details-panel__section");
    const table = el("table", "table game-list");
    const head = el("tr");
    for (const [text, wide] of [["Game"], ["Result"], ["K/D/A"], ["CS"], ["Gold", 1], ["Damage", 1], ["Vision", 1], ["KP", 1], ["Dmg %", 1], ["CS@10", 1]]) {
      const th = el("th", wide ? "hide-below-md" : "", text);
      th.scope = "col";
      head.append(th);
    }
    const thead = el("thead");
    thead.append(head);
    const tbody = el("tbody");
    for (const g of games.slice(0, 5)) {
      const row = el("tr");
      const game = el("th", "game-list__game");
      game.scope = "row";
      const champ = el("span", "game-list__champ");
      game.append(champ);
      const iconBox = el("span", "champ-row__icon");
      iconBox.setAttribute("aria-hidden", "true");
      iconBox.append(el("span", "", g.champion.name.slice(0, 2)), championImg(championIcon(g.champion.id)));
      const who = el("span", "game-list__who");
      const when = new Date(g.playedAt).toLocaleString("en-GB", { weekday: "short", day: "2-digit", month: "2-digit", hour: "2-digit", minute: "2-digit", timeZone: "America/Sao_Paulo" });
      who.append(el("span", "game-list__champion", g.champion.name), el("span", "game-list__meta", `${when} · ${QUEUE[g.queue] ?? "Championship"} · ${formatValue(g.duration, "seconds")}`));
      champ.append(iconBox, who);
      const result = el("span", g.win ? "chip chip--success" : "chip");
      result.append(icon(g.win ? "check" : "cross"), g.win ? "Win" : "Loss");
      const cell = (text, wide) => el("td", wide ? "hide-below-md" : "", text);
      const compact = (v) => v.toLocaleString("en", { notation: "compact", maximumFractionDigits: 1 });
      const resultCell = el("td");
      resultCell.append(result);
      row.append(
        game,
        resultCell,
        cell(`${g.kills}/${g.deaths}/${g.assists}`),
        cell(String(g.cs)),
        cell(compact(g.gold), 1),
        cell(compact(g.damage), 1),
        cell(String(g.visionScore), 1),
        cell(g.killParticipation === null ? "—" : `${formatValue(g.killParticipation, "count")}%`, 1),
        cell(g.damageShare === null ? "—" : `${formatValue(g.damageShare, "count")}%`, 1),
        cell(g.csAt10 === null ? "—" : String(g.csAt10), 1),
      );
      tbody.append(row);
    }
    table.append(el("caption", "sr-only", "Latest games, newest first"), thead, tbody);
    list.append(el("h4", "details-panel__title", "Latest ranked games"), table);
    body.append(timeline, list);
  }

  // Counts, quick links, teaser and pager position, from the same data.
  const teamsOf = (cards) => [...new Map(cards.filter((c) => c.player.team).map((c) => [c.player.team.id, c.player.team])).values()];
  for (const count of document.querySelectorAll("[data-count]")) {
    const kind = count.dataset.count;
    const rostered = kind === "teams";
    count.textContent = String(kind === "roles" ? PLAYERS.length : PLAYERS.filter((c) => Boolean(c.player.team) === rostered).length);
  }
  for (const jump of document.querySelectorAll("[data-players-jump]")) {
    for (const team of teamsOf(PLAYERS)) {
      const link = el("a", "team-link");
      link.href = `#${team.tag.toLowerCase()}`;
      link.append(teamTag(team), el("span", "sr-only", team.name));
      jump.append(link);
    }
  }
  for (const grid of document.querySelectorAll("[data-team-teaser]")) {
    for (const team of teamsOf(PLAYERS)) {
      const card = el("article", "card card--team team-teaser");
      paintTeam(card, team);
      const title = el("h4", "team-teaser__title");
      const link = el("a", "team-link team-teaser__team");
      link.href = `#${team.tag.toLowerCase()}`;
      link.append(teamTag(team), el("span", "team-link__name", team.name));
      title.append(link);
      const players = el("ul", "team-teaser__players");
      for (const c of PLAYERS.filter((p) => p.player.team?.id === team.id)) {
        const item = el("li");
        const name = el("a", "", c.player.nickname);
        name.href = "#player-page";
        item.append(name);
        players.append(item);
      }
      card.append(title, players);
      grid.append(card);
    }
  }
  for (const count of document.querySelectorAll("[data-pager-count]")) {
    if (!pageCard) continue;
    const members = teamMates(pageCard);
    const i = members.indexOf(pageCard);
    count.textContent = `${i + 1} of ${members.length}`;
    // Below md the buttons name the neighbors; from md they are arrows.
    const pager = count.closest(".player-pager");
    for (const [side, mate, word] of [["prev", members[i - 1], "Previous"], ["next", members[i + 1], "Next"]]) {
      const button = pager.querySelector(`.player-pager__${side}`);
      button.disabled = !mate;
      button.setAttribute("aria-label", mate ? `${word}: ${mate.player.nickname}` : word);
      button.querySelector(".player-pager__label").textContent = mate?.player.nickname ?? word;
    }
  }

  // Player cards: pointer tilt.
  const canTilt = matchMedia("(hover: hover) and (prefers-reduced-motion: no-preference)");
  for (const card of document.querySelectorAll(".player-card")) {
    const tilt = card.querySelector(".player-card__tilt");
    tilt.addEventListener("pointermove", (event) => {
      if (!canTilt.matches) return;
      const rect = tilt.getBoundingClientRect();
      const x = (event.clientX - rect.left) / rect.width;
      const y = (event.clientY - rect.top) / rect.height;
      tilt.style.setProperty("--tilt-x", `${((0.5 - y) * 10).toFixed(2)}deg`);
      tilt.style.setProperty("--tilt-y", `${((x - 0.5) * 12).toFixed(2)}deg`);
      card.style.setProperty("--sheen-x", `${(x * 100).toFixed(1)}%`);
      card.style.setProperty("--sheen-y", `${(y * 100).toFixed(1)}%`);
      card.setAttribute("data-tilting", "");
    });
    tilt.addEventListener("pointerleave", () => {
      tilt.style.removeProperty("--tilt-x");
      tilt.style.removeProperty("--tilt-y");
      card.removeAttribute("data-tilting");
    });
  }

  // Segmented control: one pressed option per group.
  for (const group of document.querySelectorAll(".segmented")) {
    group.addEventListener("click", (event) => {
      const picked = event.target.closest(".segmented__option");
      if (!picked) return;
      for (const option of group.querySelectorAll(".segmented__option")) {
        option.setAttribute("aria-pressed", String(option === picked));
      }
    });
  }

  // Month calendar: a day with agreed series shows them on hover, focus or
  // tap, centered on the day and clamped inside the month — as in the app.
  // One tooltip open at a time, across months. It stays while the mouse is on
  // its day or on itself, or while its day has focus (WCAG 1.4.13).
  let openDay = null;
  const hideTips = () => {
    for (const tip of document.querySelectorAll(".cal__tooltip")) tip.hidden = true;
    openDay = null;
  };
  for (const day of document.querySelectorAll("button.cal__cell[data-tip]")) {
    const month = day.closest(".cal");
    const tip = document.getElementById(day.dataset.tip);
    const show = () => {
      hideTips();
      openDay = day;
      tip.hidden = false;
      const box = month.getBoundingClientRect();
      const cell = day.getBoundingClientRect();
      const half = tip.offsetWidth / 2;
      tip.style.left = `${Math.min(Math.max(cell.left + cell.width / 2 - box.left, half), box.width - half)}px`;
      tip.style.top = `${cell.bottom - box.top}px`;
    };
    const leave = (event) => {
      if (event.pointerType !== "mouse" || openDay !== day || document.activeElement === day) return;
      if (!(day.contains(event.relatedTarget) || tip.contains(event.relatedTarget))) hideTips();
    };
    day.addEventListener("pointerenter", (event) => event.pointerType === "mouse" && show());
    day.addEventListener("pointerleave", leave);
    tip.addEventListener("pointerleave", leave);
    day.addEventListener("focus", show);
    day.addEventListener("blur", () => {
      if (openDay === day && !day.matches(":hover") && !tip.matches(":hover")) hideTips();
    });
    day.addEventListener("click", show);
  }
  // Escape closes it from anywhere: after a hover, focus is not on the day.
  document.addEventListener("keydown", (event) => event.key === "Escape" && hideTips());
  // Touch has no pointer leave: a tap anywhere but a day or the tooltip closes it.
  document.addEventListener("pointerdown", (event) => {
    if (!event.target.closest("button.cal__cell, .cal__tooltip")) hideTips();
  });

  // Series entrance, replayed on demand (the app runs it once per stage).
  for (const button of document.querySelectorAll("[data-replay]")) {
    const box = document.getElementById(button.dataset.replay);
    button.addEventListener("click", () => {
      box.dataset.reveal = "waiting";
      requestAnimationFrame(() => requestAnimationFrame(() => (box.dataset.reveal = "shown")));
    });
  }

  // Date-time picker — reference for web/src/components/DateTimePicker.tsx.
  // Civil dates ("YYYY-MM-DD") parse as UTC midnight: day math never shifts.
  const DAY = 86_400_000;
  const isoDay = (ms) => new Date(ms).toISOString().slice(0, 10);
  const addDays = (date, n) => isoDay(Date.parse(date) + n * DAY);
  const addMonths = (date, n) => {
    const [y, m, d] = date.split("-").map(Number);
    return isoDay(Date.UTC(y, m - 1 + n, Math.min(d, new Date(Date.UTC(y, m + n, 0)).getUTCDate())));
  };
  const weekday = (date) => (new Date(Date.parse(date)).getUTCDay() + 6) % 7; // Monday = 0
  const lastDay = (month) => addDays(addMonths(`${month}-01`, 1), -1);
  const utc = (options) => new Intl.DateTimeFormat("en-GB", { timeZone: "UTC", ...options });
  // "21:30", "9:05", or digits only ("2130") for keypads without a colon.
  const reTime = /^(?<hour>[01]?\d|2[0-3]):?(?<minute>[0-5]\d)$/;
  const STEPS = {
    ArrowLeft: (d) => addDays(d, -1),
    ArrowRight: (d) => addDays(d, 1),
    ArrowUp: (d) => addDays(d, -7),
    ArrowDown: (d) => addDays(d, 7),
    Home: (d) => addDays(d, -weekday(d)),
    End: (d) => addDays(d, 6 - weekday(d)),
    PageUp: (d) => addMonths(d, -1),
    PageDown: (d) => addMonths(d, 1),
  };

  for (const field of document.querySelectorAll("[data-picker]")) {
    const { min, max, today } = field.dataset;
    const state = { date: field.dataset.date ?? null, time: field.dataset.time ?? null, focus: today };
    const trigger = field.querySelector(".dtp__trigger");
    const value = trigger.querySelector("[id]");
    const panel = field.querySelector(".dtp__panel");
    const title = panel.querySelector(".cal__title");
    const [prev, next] = panel.querySelectorAll(".dtp__nav");
    const body = panel.querySelector("tbody");
    const quick = panel.querySelectorAll(".segmented__option");
    const other = panel.querySelector("input");
    const otherError = panel.querySelector(".field__error");
    const clamp = (d) => (d < min ? min : d > max ? max : d);

    const render = (focusGrid) => {
      const month = state.focus.slice(0, 7);
      title.textContent = `${utc({ month: "long" }).format(new Date(Date.parse(`${month}-01`)))} `;
      title.append(el("span", "cal__year", month.slice(0, 4)));
      prev.disabled = min >= `${month}-01`;
      next.disabled = max <= lastDay(month);
      body.replaceChildren();
      for (let monday = addDays(`${month}-01`, -weekday(`${month}-01`)); monday <= lastDay(month); monday = addDays(monday, 7)) {
        const row = el("tr");
        for (let i = 0; i < 7; i++) {
          const date = addDays(monday, i);
          const cell = el("td");
          if (date.slice(0, 7) === month) {
            const weekend = weekday(date) >= 5; // games are ideally played then
            cell.className = ["cal__day", date === today && "cal__day--today", weekend && "cal__day--weekend"].filter(Boolean).join(" ");
            cell.dataset.date = date;
            cell.tabIndex = date === state.focus ? 0 : -1;
            cell.setAttribute("aria-selected", String(date === state.date));
            if (date < min || date > max) cell.setAttribute("aria-disabled", "true");
            if (date === today) cell.setAttribute("aria-current", "date");
            const inner = el("div", "cal__cell");
            const num = el("span", "cal__num", String(Number(date.slice(8))));
            num.setAttribute("aria-hidden", "true");
            const full = utc({ dateStyle: "full" }).format(new Date(Date.parse(date)));
            inner.append(num);
            if (weekend) {
              const ball = ballTemplate.content.firstElementChild.cloneNode(true);
              ball.classList.add("ball--sm");
              inner.append(ball);
            }
            inner.append(el("span", "sr-only", [full, date === today && "today", weekend && "weekend, preferred"].filter(Boolean).join(", ")));
            cell.append(inner);
          }
          row.append(cell);
        }
        body.append(row);
      }
      for (const option of quick) option.setAttribute("aria-pressed", String(option.textContent === state.time));
      other.value = state.time ?? "";
      const day = state.date && utc({ weekday: "short", day: "2-digit", month: "2-digit" }).format(new Date(Date.parse(state.date)));
      value.textContent =
        day && state.time ? `${day} ${state.time}` : day ? `${day} · time missing` : state.time ? `${state.time} · day missing` : "Pick a day and time";
      value.classList.toggle("text-muted", !(day && state.time));
      if (focusGrid) body.querySelector('[tabindex="0"]').focus();
    };
    const setOpen = (open) => {
      panel.hidden = !open;
      trigger.setAttribute("aria-expanded", String(open));
      // The pick, else the range's first Saturday: its weekend.
      if (open) state.focus = clamp(state.date ?? addDays(min, (5 - weekday(min) + 7) % 7));
      render(open);
      if (!open) trigger.focus();
    };
    const pick = (date) => {
      if (date < min || date > max) return;
      state.date = state.focus = date;
      render(true);
    };
    const commitOther = () => {
      const groups = reTime.exec(other.value.trim())?.groups;
      otherError.hidden = !!groups || other.value.trim() === "";
      other.toggleAttribute("aria-invalid", !otherError.hidden);
      if (otherError.hidden) other.removeAttribute("aria-describedby");
      else other.setAttribute("aria-describedby", otherError.id);
      if (!groups) return;
      state.time = `${groups.hour.padStart(2, "0")}:${groups.minute}`;
      render(false);
    };

    trigger.addEventListener("click", () => setOpen(panel.hidden));
    panel.querySelector(".dtp__done").addEventListener("click", () => setOpen(false));
    field.addEventListener("keydown", (event) => {
      if (event.key !== "Escape" || panel.hidden) return;
      event.preventDefault();
      setOpen(false);
    });
    for (const nav of [prev, next]) {
      nav.addEventListener("click", () => {
        state.focus = clamp(addMonths(state.focus, Number(nav.dataset.month)));
        render(false);
      });
    }
    body.addEventListener("click", (event) => {
      const cell = event.target.closest("td[data-date]");
      if (cell) pick(cell.dataset.date);
    });
    body.addEventListener("keydown", (event) => {
      if (event.key === "Enter" || event.key === " ") {
        event.preventDefault();
        pick(state.focus);
      } else if (STEPS[event.key]) {
        event.preventDefault();
        state.focus = clamp(STEPS[event.key](state.focus));
        render(true);
      }
    });
    for (const option of quick) {
      option.addEventListener("click", () => {
        state.time = option.textContent;
        otherError.hidden = true;
        render(false);
      });
    }
    other.addEventListener("blur", commitOther);
    other.addEventListener("keydown", (event) => {
      if (event.key !== "Enter") return;
      event.preventDefault();
      commitOther();
    });
    render(false);
  }

  // Sidebar (from lg): every section and component group, built from the
  // headings, so a new group shows up without touching this list. Marked
  // current: the last one whose heading reached the line a jump lands it on
  // (scroll-padding-top), or the last of all once the page's end is reached.
  // A jump (a sidebar link, the URL's hash) marks its target instead until
  // the reader scrolls on: the last groups never reach the line.
  const toc = document.querySelector(".manual-toc");
  if (toc) {
    const slug = (text) =>
      text
        .toLowerCase()
        .normalize("NFD")
        .replace(/[^a-z0-9]+/g, "-")
        .replace(/^-|-$/g, "");
    const links = new Map(); // heading's box → its link
    const linkTo = (box, text) => {
      const link = el("a", "", text);
      link.href = `#${box.id}`;
      links.set(box, link);
      const item = el("li");
      item.append(link);
      return item;
    };
    const list = el("ol");
    for (const section of document.querySelectorAll("main > .section")) {
      const item = linkTo(section, section.querySelector(".section__title").textContent);
      const groups = section.querySelectorAll(":scope > .manual-group");
      if (groups.length > 0) {
        const sub = el("ol");
        for (const group of groups) {
          const name = group.querySelector(".manual-group__title").textContent;
          group.id ||= `${section.id}-${slug(name)}`;
          sub.append(linkTo(group, name));
        }
        item.append(sub);
      }
      list.append(item);
    }
    toc.append(list);

    const boxes = [...links.keys()];
    let target = null; // the box jumped to, until the reader scrolls on
    let pending = false;
    const markCurrent = () => {
      pending = false;
      const root = document.documentElement;
      const line = parseFloat(getComputedStyle(root).scrollPaddingTop) + 1;
      const atEnd = scrollY + innerHeight >= root.scrollHeight - 1;
      const reached = atEnd ? boxes.at(-1) : boxes.findLast((box) => box.getBoundingClientRect().top <= line);
      const current = target ?? reached ?? boxes[0];
      const section = current.closest(".section");
      for (const [box, link] of links) {
        if (box === current || box === section) link.setAttribute("aria-current", "true");
        else link.removeAttribute("aria-current");
      }
      links.get(current).scrollIntoView({ block: "nearest" });
    };
    addEventListener(
      "scroll",
      () => {
        if (!pending) requestAnimationFrame(markCurrent);
        pending = true;
      },
      { passive: true },
    );
    const jumpTo = (id) => {
      const box = document.getElementById(id);
      if (!links.has(box)) return;
      target = box;
      markCurrent();
    };
    toc.addEventListener("click", (event) => {
      const link = event.target.closest("a");
      if (link) jumpTo(link.hash.slice(1));
    });
    addEventListener("hashchange", () => jumpTo(location.hash.slice(1)));
    // The reader's own input ends a jump (it runs before a link's click).
    for (const type of ["wheel", "touchstart", "keydown", "pointerdown"]) {
      addEventListener(type, () => (target = null), { capture: true, passive: true });
    }
    jumpTo(location.hash.slice(1));
    markCurrent();
  }

  // Nav menu below lg
  const nav = document.querySelector(".nav");
  const toggle = nav?.querySelector(".nav__toggle");
  if (toggle) {
    const setOpen = (open) => {
      nav.toggleAttribute("data-open", open);
      toggle.setAttribute("aria-expanded", String(open));
    };
    toggle.addEventListener("click", () => setOpen(!nav.hasAttribute("data-open")));
    nav.addEventListener("click", (event) => {
      if (event.target.closest(".nav__link")) setOpen(false);
    });
  }

  // Dialogs
  for (const opener of document.querySelectorAll("[data-dialog]")) {
    const dialog = document.getElementById(opener.dataset.dialog);
    opener.addEventListener("click", () => dialog.showModal());
  }
})();
