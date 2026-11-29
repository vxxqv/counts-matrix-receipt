"use strict";

const MAX_BYTES = 16 * 1024 * 1024;
const SHARING_FORMAT = "counts-matrix-receipt-summary-v1";
const matrixCounts = ["rows", "columns", "tripletCount", "duplicateTriplets", "explicitZeros", "nonzeroCount"];
const sources = { matrix: "Matrix file", features: "Feature file", observations: "Observation file" };
const orientations = {
  "feature-by-observation": "Features × observations",
  "observation-by-feature": "Observations × features",
};
const examples = {
  equivalent: {
    label: "Equivalent SciPy and R exports",
    path: "./examples/equivalent.json",
    description: "R coalesced a repeated coordinate, reordered both axes, and transposed this synthetic SciPy export. The labelled integer counts and semantic fingerprints agree.",
  },
  drift: {
    label: "Changed counts with identical totals",
    path: "./examples/drift.json",
    description: "The synthetic candidate changes four coordinates. An independent R check found identical per-feature totals, per-observation totals, and nonzero counts after alignment.",
  },
  sharing: {
    label: "Counts-only summary",
    path: "./examples/drift-summary.json",
    description: "The same four differences as the detailed example, with dimensions and totals for review.",
  },
};
const number = new Intl.NumberFormat("en");
const el = (id) => document.getElementById(id);
const caseButtons = Array.from(document.querySelectorAll("[data-case]"));
let loadVersion = 0;

function make(tag, text = "", className = "") {
  const node = document.createElement(tag);
  node.textContent = text;
  if (className) node.className = className;
  return node;
}

function object(value) {
  if (!value || typeof value !== "object" || Array.isArray(value)) throw new Error("A receipt field is missing or malformed.");
  return value;
}

function quantity(value) {
  if (!Number.isSafeInteger(value) || value < 0) throw new Error("A receipt count is invalid.");
  return value;
}

function id(value) {
  if (typeof value !== "string" || !value.trim() || value.length > 4096) throw new Error("A receipt contains an invalid ID.");
  return value;
}

function fingerprint(value) {
  if (typeof value !== "string" || !/^[0-9a-f]{64}$/u.test(value)) throw new Error("A receipt fingerprint is invalid.");
  return value;
}

function exactCount(value) {
  if (typeof value !== "string" || !/^(0|[1-9][0-9]{0,1023})$/u.test(value)) {
    throw new Error("An exact count must be a nonnegative decimal string.");
  }
  return value;
}

function readSummary(value, sharing) {
  const summary = object(value);
  if (!Object.hasOwn(orientations, summary.orientation) || !["integer", "real"].includes(summary.field)) {
    throw new Error("A source has an unsupported orientation or Matrix Market field.");
  }
  for (const key of matrixCounts) {
    quantity(summary[key]);
  }
  if (sharing) {
    requireAllowedFields(summary, ["orientation", "field", ...matrixCounts]);
    return summary;
  }
  fingerprint(summary.semanticSha256);
  for (const key of Object.keys(sources)) fingerprint(summary.sources?.[key]?.sha256);
  return summary;
}

function readAxis(value, sharing) {
  const axis = object(value);
  quantity(axis.addedCount);
  quantity(axis.removedCount);
  if (typeof axis.orderChanged !== "boolean") {
    throw new Error("An axis is missing its shared-ID order result.");
  }
  if (sharing) {
    requireAllowedFields(axis, ["addedCount", "removedCount", "orderChanged"]);
    return { ...axis, addedSample: [], removedSample: [] };
  }
  if (!Array.isArray(axis.addedSample) ||
      !Array.isArray(axis.removedSample) || axis.addedSample.length > axis.addedCount ||
      axis.removedSample.length > axis.removedCount) {
    throw new Error("An axis is missing its change totals or sampled IDs.");
  }
  axis.addedSample.forEach(id);
  axis.removedSample.forEach(id);
  return axis;
}

function requireAllowedFields(value, allowed) {
  if (Object.keys(value).some((key) => !allowed.includes(key))) {
    throw new Error("A counts-only summary contains an unexpected field.");
  }
}

function readReport(text) {
  let value;
  try {
    value = JSON.parse(text.replace(/^\uFEFF/u, ""));
  } catch {
    throw new Error("This file is not valid JSON.");
  }
  const sharing = value?.format === SHARING_FORMAT;
  if (!["equal", "different"].includes(value?.state) ||
      (!sharing && (value.schemaVersion !== 1 || !Array.isArray(value.changes) || typeof value.changesTruncated !== "boolean"))) {
    throw new Error("Expected a Counts Matrix Receipt or counts-only summary.");
  }
  if (sharing) {
    requireAllowedFields(value, ["format", "state", "baseline", "candidate", "axes", "changedCount"]);
    requireAllowedFields(object(value.axes), ["features", "observations"]);
  }
  const baseline = readSummary(value.baseline, sharing);
  const candidate = readSummary(value.candidate, sharing);
  const axes = { features: readAxis(value.axes?.features, sharing), observations: readAxis(value.axes?.observations, sharing) };
  const changedCount = quantity(value.changedCount);
  const changes = sharing ? [] : value.changes.map((entry) => ({
    featureId: id(entry?.featureId),
    observationId: id(entry?.observationId),
    baseline: exactCount(entry?.baseline),
    candidate: exactCount(entry?.candidate),
  }));
  const hasDrift = changedCount > 0 || Object.values(axes).some((axis) => axis.addedCount > 0 || axis.removedCount > 0);
  if ((value.state === "different") !== hasDrift || changedCount < changes.length ||
      (!sharing && value.changesTruncated !== (changedCount > changes.length))) {
    throw new Error("The receipt totals do not match its reported differences.");
  }
  return { state: value.state, baseline, candidate, axes, changedCount, changes, truncated: Boolean(value.changesTruncated), sharing };
}

function tableHeader(labels) {
  const head = make("thead");
  const row = make("tr");
  for (const label of labels) {
    const cell = make("th", label);
    cell.scope = "col";
    row.append(cell);
  }
  head.append(row);
  return head;
}

function rowHeading(label) {
  const cell = make("th", label);
  cell.scope = "row";
  return cell;
}

function pair(baseline, candidate, className) {
  const cell = make("td", "", className);
  cell.append(document.createTextNode(baseline), make("span", " → "), document.createTextNode(candidate));
  cell.setAttribute("aria-label", `Baseline ${baseline}, candidate ${candidate}`);
  return cell;
}

function blockSum(cells, key) {
  return String(cells.reduce((sum, cell) => sum + BigInt(cell[key]), 0n));
}

function renderBlock(changes) {
  if (changes.length !== 4) return null;
  const features = [...new Set(changes.map((change) => change.featureId))];
  const observations = [...new Set(changes.map((change) => change.observationId))];
  if (features.length !== 2 || observations.length !== 2) return null;
  const block = features.map((feature) => observations.map((observation) =>
    changes.find((change) => change.featureId === feature && change.observationId === observation)));
  if (block.flat().some((cell) => !cell)) return null;

  const table = make("table", "", "evidence-table matrix-table");
  table.append(make("caption", "Baseline → candidate. Totals sum only the displayed 2 × 2 block."),
    tableHeader(["Feature / observation", ...observations, "Block row sum"]));
  const body = make("tbody");
  for (const [index, cells] of block.entries()) {
    const row = make("tr");
    row.append(rowHeading(features[index]), ...cells.map(({ baseline, candidate }) => pair(baseline, candidate, "coordinate")),
      pair(blockSum(cells, "baseline"), blockSum(cells, "candidate"), "totals"));
    body.append(row);
  }
  const footer = make("tfoot");
  const total = make("tr");
  total.append(rowHeading("Block column sum"));
  for (const index of observations.keys()) {
    const cells = block.map((row) => row[index]);
    total.append(pair(blockSum(cells, "baseline"), blockSum(cells, "candidate"), "totals"));
  }
  total.append(make("td", "—"));
  footer.append(total);
  table.append(body, footer);
  return table;
}

function renderList(changes) {
  const table = make("table", "", "evidence-table");
  table.setAttribute("aria-label", "Count changes by feature and observation");
  table.append(tableHeader(["Feature ID", "Observation ID", "Baseline", "Candidate"]));
  const body = make("tbody");
  for (const change of changes) {
    const row = make("tr");
    row.append(make("td", change.featureId), make("td", change.observationId),
      make("td", change.baseline), make("td", change.candidate));
    body.append(row);
  }
  table.append(body);
  return table;
}

function showCoordinates(report) {
  const note = el("count-note");
  const content = el("coordinates");
  content.replaceChildren();
  if (!report.changedCount) {
    note.textContent = "No changed counts were recorded.";
    return;
  }
  const size = number.format(report.changedCount);
  note.textContent = report.truncated
    ? `The receipt shows ${number.format(report.changes.length)} of ${size} changed coordinates.`
    : `${size} ${report.changedCount === 1 ? "coordinate changed" : "coordinates changed"} after matching IDs.`;
  if (report.changes.length) {
    const block = report.truncated ? null : renderBlock(report.changes);
    content.append(block ?? renderList(report.changes));
  }
}

function axisLabel(axis) {
  if (!axis.addedCount && !axis.removedCount) return "Same ID set";
  return `${number.format(axis.addedCount)} added · ${number.format(axis.removedCount)} removed`;
}

function showAxes(axes) {
  const cards = Object.entries(axes).map(([key, axis]) => {
    const article = make("article", "", "axis");
    article.append(make("h4", key === "features" ? "Feature IDs" : "Observation IDs"),
      make("p", `${axisLabel(axis)}. ${axis.orderChanged ? "Shared IDs reordered." : "Shared ID order matches."}`));
    for (const [label, ids] of [["Added sample", axis.addedSample], ["Removed sample", axis.removedSample]]) {
      if (ids.length === 0) continue;
      article.append(make("p", label));
      const list = make("ul", "", "axis-samples");
      for (const item of ids) {
        const row = make("li");
        row.append(make("code", item));
        list.append(row);
      }
      article.append(list);
    }
    return article;
  });
  el("axis-details").replaceChildren(...cards);
}

function showRepresentation(baseline, candidate, sharing) {
  const metrics = [
    ["Orientation", (side) => orientations[side.orientation]],
    ["Raw dimensions", (side) => `${number.format(side.rows)} × ${number.format(side.columns)}`],
    ["Matrix Market field", (side) => side.field],
    ["Sparse triplets", (side) => number.format(side.tripletCount)],
    ["Repeated triplets", (side) => number.format(side.duplicateTriplets)],
    ["Explicit zero triplets", (side) => number.format(side.explicitZeros)],
    ["Nonzero coordinates", (side) => number.format(side.nonzeroCount)],
  ];
  if (!sharing) metrics.push(["Semantic fingerprint", (side) => `${side.semanticSha256.slice(0, 12)}…`]);
  const body = make("tbody");
  for (const [label, read] of metrics) {
    const row = make("tr");
    row.append(rowHeading(label), make("td", read(baseline)), make("td", read(candidate)));
    body.append(row);
  }
  el("representation-table").replaceChildren(tableHeader(["Field", "Baseline", "Candidate"]), body);
  const hashes = el("hash-list");
  hashes.replaceChildren();
  if (sharing) return;
  for (const [label, side] of [["Baseline", baseline], ["Candidate", candidate]]) {
    hashes.append(make("dt", `${label} semantic`), make("dd", side.semanticSha256, "mono"));
    for (const [key, name] of Object.entries(sources)) {
      hashes.append(make("dt", `${label} ${name.toLowerCase()}`), make("dd", side.sources[key].sha256, "mono"));
    }
  }
}

function showReport(report, label, exampleKey) {
  el("report-source").textContent = label;
  const example = exampleKey && examples[exampleKey];
  const notice = el("example-note");
  notice.hidden = !example;
  notice.textContent = example?.description ?? "";
  for (const button of caseButtons) button.setAttribute("aria-pressed", String(button.dataset.case === exampleKey));
  el("compare-state").textContent = report.state === "equal" ? "Equal by ID" : "Different by ID";
  el("compare-state").dataset.state = report.state;
  el("changed-count").textContent = number.format(report.changedCount);
  el("features-state").textContent = axisLabel(report.axes.features);
  el("observations-state").textContent = axisLabel(report.axes.observations);
  el("sharing-boundary").hidden = !report.sharing;
  el("exact-evidence").hidden = report.sharing;
  if (report.sharing) el("coordinates").replaceChildren();
  else showCoordinates(report);
  showAxes(report.axes);
  showRepresentation(report.baseline, report.candidate, report.sharing);
  el("semantic-note").hidden = report.sharing;
  el("representation").open = true;
  el("fingerprints").hidden = report.sharing;
  el("fingerprints").open = false;
  el("report").hidden = false;
  el("empty").hidden = true;
}

function setNotice(text = "", isError = false) {
  const notice = el("notice");
  notice.textContent = text;
  notice.toggleAttribute("data-error", isError);
}

el("open-local").addEventListener("click", () => el("receipt-file").click());
el("receipt-file").addEventListener("change", async (event) => {
  const input = event.currentTarget;
  const [file] = input.files;
  input.value = "";
  if (!file) return;
  const request = ++loadVersion;
  setNotice();
  try {
    if (file.size > MAX_BYTES) throw new Error("Choose a JSON receipt up to 16 MiB.");
    const report = readReport(await file.text());
    if (request === loadVersion) showReport(report, `Local ${report.sharing ? "summary" : "receipt"} · ${file.name}`);
  } catch (error) {
    if (request === loadVersion) setNotice(error.message, true);
  }
});

async function loadExample(key, initial = false) {
  const example = examples[key];
  const request = ++loadVersion;
  setNotice();
  try {
    const response = await fetch(example.path, { credentials: "omit" });
    if (!response.ok) throw new Error("Example unavailable");
    const report = readReport(await response.text());
    if (request === loadVersion) showReport(report, example.label, key);
  } catch {
    if (request === loadVersion && !initial) setNotice("The example could not be opened. Choose a local receipt to continue.", true);
  }
}

for (const button of caseButtons) button.addEventListener("click", () => loadExample(button.dataset.case));
if (["http:", "https:"].includes(location.protocol)) loadExample("equivalent", true);
