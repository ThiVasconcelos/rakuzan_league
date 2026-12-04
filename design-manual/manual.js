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

  // Admin rule for team colors (README.md → Team colors).
  const MIN_TAG_TEXT = 4.5;
  const MIN_VS_BG = 3;
  const MIN_TEXT = 4.5;
  const MIN_GRAPHIC = 3;
  const LIGHT = "#ffffff";

  // WCAG 2.x relative luminance of a #rrggbb color.
  const luminance = (hex) => {
    const n = Number.parseInt(hex.slice(1), 16);
    const linear = [n >> 16, (n >> 8) & 255, n & 255].map((v) => {
      const c = v / 255;
      return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
    });
    return 0.2126 * linear[0] + 0.7152 * linear[1] + 0.0722 * linear[2];
  };

  const contrast = (a, b) => {
    const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
    return (hi + 0.05) / (lo + 0.05);
  };

  // Tag text is whichever of white / page background reads better on the team color.
  const teamForeground = (color) => {
    const dark = token("--color-bg");
    return contrast(LIGHT, color) >= contrast(dark, color) ? LIGHT : dark;
  };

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

  // Swatches
  for (const grid of document.querySelectorAll("[data-swatches]")) {
    for (const name of words(grid.dataset.swatches)) {
      const swatch = el("div", "swatch");
      const chip = el("span", "swatch__chip");
      chip.style.background = `var(${name})`;
      const text = el("div");
      text.append(el("div", "swatch__name", name), el("div", "swatch__value", token(name)));
      swatch.append(chip, text);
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
      const fg = teamForeground(color);
      const tagRatio = contrast(fg, color);
      const bgRatio = contrast(color, token("--color-bg"));
      const ok = tagRatio >= MIN_TAG_TEXT && bgRatio >= MIN_VS_BG;
      paintTag(preview, color);
      output.className = ok ? "verdict--pass" : "verdict--fail";
      output.textContent =
        `${ok ? "Accepted" : "Rejected"} — tag text ${fg} at ${tagRatio.toFixed(2)}:1 ` +
        `(min ${MIN_TAG_TEXT}), vs page ${bgRatio.toFixed(2)}:1 (min ${MIN_VS_BG}).`;
    };
    picker.addEventListener("input", check);
    check();
  }

  // Champion images from Data Dragon. One pinned version; the app serves
  // them through its own cache. On failure the placeholder stays visible.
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

  // Radar chart — reference implementation for the app's component.
  // Axes run 0–100. Series 1 uses circle markers, series 2 squares, so
  // identity never rests on color alone; the legend and an sr-only table
  // carry every value.
  const SVG_NS = "http://www.w3.org/2000/svg";
  const RADIUS = 90;
  const RINGS = [0.25, 0.5, 0.75, 1];
  const SERIES_COLORS = ["--color-series-1", "--color-series-2"];

  const svgEl = (tag, attrs = {}) => {
    const node = document.createElementNS(SVG_NS, tag);
    for (const [key, value] of Object.entries(attrs)) node.setAttribute(key, value);
    return node;
  };

  const renderRadar = (box) => {
    const { axes, series } = JSON.parse(box.dataset.radar);
    const angle = (i) => -Math.PI / 2 + (i * 2 * Math.PI) / axes.length;
    const at = (i, scale) => [Math.cos(angle(i)) * RADIUS * scale, Math.sin(angle(i)) * RADIUS * scale];
    const polygon = (scales) => scales.map((s, i) => at(i, s).map((n) => n.toFixed(1)).join(",")).join(" ");

    const legend = el("ul", "legend");
    series.forEach((s, i) => {
      const item = el("li", `legend__item${i === 1 ? " legend__item--square" : ""}`, s.name);
      item.style.setProperty("--series", `var(${SERIES_COLORS[i]})`);
      legend.append(item);
    });

    const svg = svgEl("svg", { viewBox: "-150 -120 300 240", "aria-hidden": "true" });
    for (const ring of RINGS) {
      svg.append(svgEl("polygon", { class: "radar__grid", points: polygon(axes.map(() => ring)) }));
    }

    const tooltip = el("div", "radar__tooltip");
    tooltip.hidden = true;
    axes.forEach((name, i) => {
      const axis = svgEl("g", { class: "radar__axis", tabindex: "0" });
      const [x, y] = at(i, 1);
      const [lx, ly] = at(i, 1.16);
      const cos = Math.cos(angle(i));
      const sin = Math.sin(angle(i));
      const label = svgEl("text", {
        class: "radar__axis-label",
        x: lx.toFixed(1),
        y: ly.toFixed(1),
        "text-anchor": cos > 0.3 ? "start" : cos < -0.3 ? "end" : "middle",
        "dominant-baseline": sin < -0.5 ? "auto" : sin > 0.5 ? "hanging" : "middle",
      });
      label.textContent = name;
      axis.append(
        svgEl("line", { class: "radar__grid", x1: 0, y1: 0, x2: x, y2: y }),
        svgEl("line", { class: "radar__hit", x1: 0, y1: 0, x2: x, y2: y }),
        label,
      );
      const show = () => {
        axis.classList.add("is-active");
        tooltip.textContent = `${name}\n${series.map((s) => `${s.name} ${s.values[i]}`).join(" · ")}`;
        tooltip.hidden = false;
        // Centered on the label, clamped inside the chart so the card never clips it.
        const boxRect = box.getBoundingClientRect();
        const labelRect = label.getBoundingClientRect();
        const half = tooltip.offsetWidth / 2;
        const center = labelRect.left + labelRect.width / 2 - boxRect.left;
        tooltip.style.left = `${Math.min(Math.max(center, half), boxRect.width - half)}px`;
        tooltip.style.top = `${labelRect.top - boxRect.top}px`;
      };
      const hide = () => {
        axis.classList.remove("is-active");
        tooltip.hidden = true;
      };
      axis.addEventListener("pointerenter", show);
      axis.addEventListener("pointerleave", hide);
      axis.addEventListener("focus", show);
      axis.addEventListener("blur", hide);
      svg.append(axis);
    });

    series.forEach((s, i) => {
      const group = svgEl("g", { class: "radar__series", style: `--i: ${i}; --series: var(${SERIES_COLORS[i]})` });
      const scales = s.values.map((v) => v / 100);
      group.append(svgEl("polygon", { class: "radar__area", points: polygon(scales) }));
      scales.forEach((scale, axis) => {
        const [x, y] = at(axis, scale);
        group.append(
          i === 0
            ? svgEl("circle", { class: "radar__point", cx: x.toFixed(1), cy: y.toFixed(1), r: 4 })
            : svgEl("rect", { class: "radar__point", x: (x - 4).toFixed(1), y: (y - 4).toFixed(1), width: 8, height: 8 }),
        );
      });
      svg.append(group);
    });

    // Table twin for screen readers.
    const table = el("table", "sr-only");
    const caption = el("caption", "", "Attributes from 0 to 100");
    const head = el("tr");
    head.append(el("th", "", "Attribute"), ...series.map((s) => el("th", "", s.name)));
    table.append(caption, head);
    axes.forEach((name, i) => {
      const row = el("tr");
      row.append(el("th", "", name), ...series.map((s) => el("td", "", String(s.values[i]))));
      table.append(row);
    });

    box.append(legend, svg, tooltip, table);
  };

  for (const box of document.querySelectorAll("[data-radar]")) renderRadar(box);

  // Player cards: flip (the hidden face is inert) and pointer tilt.
  const canTilt = matchMedia("(hover: hover) and (prefers-reduced-motion: no-preference)");
  for (const card of document.querySelectorAll(".player-card")) {
    const front = card.querySelector(".player-card__face--front");
    const back = card.querySelector(".player-card__face--back");
    const radar = card.querySelector(".radar");
    back.inert = true;

    card.addEventListener("click", (event) => {
      if (!event.target.closest("[data-flip]")) return;
      const flipped = !card.hasAttribute("data-flipped");
      card.toggleAttribute("data-flipped", flipped);
      front.inert = flipped;
      back.inert = !flipped;
      radar?.toggleAttribute("data-shown", flipped);
      (flipped ? back : front).querySelector("[data-flip]").focus({ preventScroll: true });
    });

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
