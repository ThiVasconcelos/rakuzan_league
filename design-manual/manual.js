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

  // Radar chart — reference implementation for the app's component.
  // Axes run 0–100. Series 1 uses circle markers, series 2 squares, so
  // identity never rests on color alone; the legend and an sr-only table
  // carry every value. Each axis is a focus stop named with its values.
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

    const svg = svgEl("svg", { viewBox: "-160 -120 320 240", role: "group" });
    for (const ring of RINGS) {
      svg.append(svgEl("polygon", { class: "radar__grid", points: polygon(axes.map(() => ring)) }));
    }

    const tooltip = el("div", "radar__tooltip");
    tooltip.hidden = true;
    tooltip.setAttribute("aria-hidden", "true"); // the focused axis already says it
    axes.forEach((name, i) => {
      const readings = series.map((s) => `${s.name} ${s.values[i]}`);
      const axis = svgEl("g", {
        class: "radar__axis",
        tabindex: "0",
        role: "img",
        "aria-label": [name, ...readings].join(", "),
      });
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
        tooltip.textContent = `${name}\n${readings.join(" · ")}`;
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

  // Player cards, mini cards, the players grid and the player page, rendered
  // from data/players.js (real cards: the JSON of GET /api/players/{id}/card)
  // — never from values written into the page. Mirrors the app's PlayerCard,
  // MiniCard and players pages, in English.
  const PLAYERS = window.MANUAL_PLAYERS ?? [];
  const JERSEY = { top: 1, jungle: 2, mid: 3, bot: 4, support: 5 };
  const LANE = { top: "Top", jungle: "Jungle", mid: "Mid", bot: "Bot", support: "Support" };
  const QUEUE = { solo: "Solo/Duo", flex: "Flex" };
  const AXIS_NAMES = {
    fighting: "Fighting",
    damage: "Damage",
    survival: "Survival",
    farming: "Farming",
    vision: "Vision",
    earlyGame: "Early game",
    precision: "Precision",
    evasion: "Evasion",
  };
  const APEX = ["MASTER", "GRANDMASTER", "CHALLENGER"];
  const decimal = (v, digits) =>
    v === null ? "—" : v.toLocaleString("en", { minimumFractionDigits: digits === 1 ? 1 : 0, maximumFractionDigits: digits });
  const percent = (v) => (v === null ? "—" : `${decimal(v, 1)}%`);
  const plural = (n, word) => `${n} ${word}${n === 1 ? "" : "s"}`;
  const tierName = (tier) => tier.charAt(0) + tier.slice(1).toLowerCase();
  const rankText = (rank) =>
    rank ? `${tierName(rank.tier)}${APEX.includes(rank.tier) ? "" : ` ${rank.division}`} · ${rank.lp} LP` : "Unranked";
  const cardRank = (card) => `${rankText(card.rank)}${card.queue === "flex" ? " · Flex" : ""}`;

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
  const silhouette = (className) => {
    const svg = svgEl("svg", { class: className, viewBox: "0 0 100 100", "aria-hidden": "true" });
    svg.append(svgEl("circle", { cx: 50, cy: 36, r: 17 }), svgEl("path", { d: "M16 100c0-22 15-36 34-36s34 14 34 36Z" }));
    return svg;
  };
  const statList = (stats, className) => {
    const dl = el("dl", className);
    for (const [label, value] of [
      ["KDA", decimal(stats.kda, 2)],
      ["CS/min", decimal(stats.csPerMin, 1)],
      ["Win rate", percent(stats.winRate)],
    ]) {
      const row = el("div");
      row.append(el("dt", "", label), el("dd", "", value));
      dl.append(row);
    }
    return dl;
  };
  const championList = (champions) => {
    const list = el("ul", "champ-list");
    for (const c of champions) {
      const icon = el("span", "champ-row__icon");
      const initials = el("span", "", c.name.slice(0, 2));
      initials.setAttribute("aria-hidden", "true");
      icon.append(initials, championImg(`${DDRAGON}/${DDRAGON_VERSION}/img/champion/${c.id}.png`));
      const name = el("span");
      name.append(el("span", "champ-row__name", c.name), el("span", "champ-row__games", plural(c.games, "game")));
      const rate = el("span", "champ-row__stat", percent(c.winRate));
      rate.append(el("small", "", "win rate"));
      const kda = el("span", "champ-row__stat", decimal(c.kda, 2));
      kda.append(el("small", "", "KDA"));
      const row = el("li", "champ-row");
      row.append(icon, name, rate, kda);
      list.append(row);
    }
    return list;
  };
  const highlightText = (h) =>
    h.kind === "axis"
      ? `Standout ${AXIS_NAMES[h.axis]} · ${h.value}`
      : h.kind === "champion"
        ? `${percent(h.winRate)} win rate on ${h.champion.name} over ${plural(h.games, "game")}`
        : plural(h.count, "pentakill");
  const highlightList = (highlights) => {
    const list = el("ul", "highlights");
    for (const h of highlights) list.append(el("li", "chip chip--accent", highlightText(h)));
    return list;
  };

  // The tilt and flip wrappers around the faces; a card without a back
  // (no Riot account) has no flip.
  const wrapFaces = (front, back) => {
    const tilt = el("div", "player-card__tilt");
    const inner = el("div", "player-card__inner");
    inner.append(front);
    if (back) inner.append(back);
    tilt.append(inner);
    return tilt;
  };

  const playerCard = (card) => {
    const { player } = card;
    const linked = card.status !== "no_riot_account";
    const article = el("article", "player-card");
    article.setAttribute("aria-label", player.nickname);
    paintTeam(article, player.team);

    const front = el("section", "player-card__face player-card__face--front");
    const top = el("div", "player-card__top");
    top.append(el("span", "player-card__position", LANE[player.position] ?? ""));
    top.append(player.team ? teamTag(player.team) : el("span", "chip chip--accent", "Free agent"));
    const media = el("div", "player-card__art");
    if (card.mainChampion) {
      const initial = el("span", "player-card__art-initial", player.nickname.slice(0, 1));
      initial.setAttribute("aria-hidden", "true");
      media.append(initial, championImg(art(card.mainChampion.id)));
      media.append(el("span", "player-card__art-caption", `Main · ${card.mainChampion.name}`));
    } else {
      media.append(silhouette("player-card__silhouette"));
    }
    if (player.position) {
      const number = el("span", "player-card__number", String(JERSEY[player.position]));
      number.setAttribute("aria-hidden", "true");
      media.append(number);
    }
    const who = el("div");
    const meta = el("p", "player-card__meta", player.riotId ?? "");
    if (linked) meta.append(el("span", "chip", cardRank(card)));
    who.append(el("h4", "player-card__name", player.nickname), meta);
    front.append(top, media, who);
    if (!linked) {
      front.append(el("p", "player-card__note", "No Riot account linked"));
      article.append(wrapFaces(front, null));
      return article;
    }
    front.append(statList(card.stats, "player-card__stats"));
    const flip = el("button", "btn btn--ghost btn--sm player-card__flip", "Performance");
    flip.type = "button";
    flip.dataset.flip = "";
    front.append(flip);

    const back = el("section", "player-card__face player-card__face--back");
    const head = el("div", "player-card__head");
    head.append(el("h4", "", "Performance"), el("span", "t-caption text-muted", `${QUEUE[card.queue]} · ${plural(card.games, "game")}`));
    const radar = el("div", "radar");
    radar.dataset.radar = JSON.stringify({
      axes: Object.values(AXIS_NAMES),
      series: [{ name: "Ranked", values: Object.keys(AXIS_NAMES).map((a) => card.axes.ranked[a] ?? 0) }],
    });
    const flipBack = el("button", "btn btn--ghost btn--sm player-card__flip", "Back to card");
    flipBack.type = "button";
    flipBack.dataset.flip = "";
    back.append(head, radar, championList(card.topChampions), highlightList(card.highlights), flipBack);
    article.append(wrapFaces(front, back));
    return article;
  };
  const miniCard = (card) => {
    const { player } = card;
    const link = el("a", "mini-card");
    link.href = "#player-page";
    paintTeam(link, player.team);
    const media = el("div", "mini-card__art");
    media.append(card.mainChampion ? championImg(art(card.mainChampion.id)) : silhouette("mini-card__silhouette"));
    if (player.position) {
      const number = el("span", "mini-card__number", String(JERSEY[player.position]));
      number.setAttribute("aria-hidden", "true");
      media.append(number);
    }
    media.append(player.team ? teamTag(player.team, "tag mini-card__team") : el("span", "chip chip--accent mini-card__team", "Free agent"));
    const body = el("div", "mini-card__body");
    body.append(
      el("span", "mini-card__name", player.nickname),
      el("span", "mini-card__position", LANE[player.position] ?? "Position to be set"),
    );
    if (card.status === "no_riot_account") body.append(el("span", "mini-card__note", "No Riot account linked"));
    else body.append(el("span", "chip", cardRank(card)), statList(card.stats, "mini-card__stats"));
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
    const { player } = card;
    layout.querySelector(".player-layout__stage").prepend(playerCard(card));
    const details = layout.querySelector(".player-details");
    details.querySelector(".player-details__name").textContent = player.nickname;
    details.querySelector(".player-details__riot").textContent = player.riotId ?? "";
    const team = details.querySelector(".team-link");
    team.prepend(teamTag(player.team));
    team.querySelector(".team-link__name").textContent = player.team.name;
    details.querySelector("[data-rank-queue]").textContent = QUEUE[card.queue];
    details.querySelector(".player-ranks__rank").textContent = rankText(card.rank);
    details.querySelector(".player-ranks__record").textContent =
      `${card.rank.wins}W ${card.rank.losses}L · ${percent((100 * card.rank.wins) / (card.rank.wins + card.rank.losses))} win rate`;
    details.querySelector("[data-champions]").append(championList(card.topChampions));
    details.querySelector("[data-highlights]").append(highlightList(card.highlights));
    details.querySelector(".player-details__note").textContent =
      `Card built from ${card.games} ${QUEUE[card.queue]} ranked games. Attributes compared with ${plural(card.axesPeers, "league player")} at the same position.`;
  }

  // Counts, quick links, teaser and pager position, from the same data.
  const teamsOf = (cards) => [...new Map(cards.filter((c) => c.player.team).map((c) => [c.player.team.id, c.player.team])).values()];
  for (const count of document.querySelectorAll("[data-count]")) {
    const rostered = count.dataset.count === "teams";
    count.textContent = String(PLAYERS.filter((c) => Boolean(c.player.team) === rostered).length);
  }
  for (const jump of document.querySelectorAll("[data-players-jump]")) {
    for (const team of teamsOf(PLAYERS)) {
      const link = el("a", "tag");
      link.href = `#${team.tag.toLowerCase()}`;
      paintTeam(link, team);
      const tag = el("span", "", team.tag);
      tag.setAttribute("aria-hidden", "true");
      link.append(tag, el("span", "sr-only", team.name));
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
            cell.className = date === today ? "cal__day cal__day--today" : "cal__day";
            cell.dataset.date = date;
            cell.tabIndex = date === state.focus ? 0 : -1;
            cell.setAttribute("aria-selected", String(date === state.date));
            if (date < min || date > max) cell.setAttribute("aria-disabled", "true");
            if (date === today) cell.setAttribute("aria-current", "date");
            const inner = el("div", "cal__cell");
            const num = el("span", "cal__num", String(Number(date.slice(8))));
            num.setAttribute("aria-hidden", "true");
            const full = utc({ dateStyle: "full" }).format(new Date(Date.parse(date)));
            inner.append(num, el("span", "sr-only", date === today ? `${full}, today` : full));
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
      if (open) state.focus = clamp(state.date ?? today);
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
