// This script fills in the web page. It gets the jobs from the app, draws the list and runs the forms.

// ---------- Parts of the page ----------

const find = (selector, inside = document) => inside.querySelector(selector);

const table = find('table');
const tableRows = find('tbody');
const emptyMessage = find('#empty');
const errorMessage = find('#error');
const searchBox = find('#search');
const statusFilter = find('#filter');

const editBox = find('#edit');
const editForm = find('#edit form');
const typeMenu = find('#type-menu');
const linkBox = find('#link');
const linkForm = find('#link form');

// ---------- What the page remembers ----------

let jobs = [];
let statuses = [];
let editingId = null;    // the job in the form, or null when adding a new one
let valuesBefore = {};   // what the form said when it opened

// ---------- Talking to the app ----------

// Sends a request to the app and returns its answer. If something is wrong, it throws an error with the reason.
async function askApp(method, path, data) {
  const request = { method };
  if (data) {
    request.headers = { 'Content-Type': 'application/json' };
    request.body = JSON.stringify(data);
  }

  let response;
  try {
    response = await fetch('/api' + path, request);
  } catch {
    throw new Error('The app is not running. Start it with rex do jobs, or docker compose up -d');
  }

  const answer = await response.json().catch(() => ({}));
  if (!response.ok) {
    throw new Error(answer.detail || 'Something went wrong');
  }
  return answer;
}

// Gets the jobs again and redraws the list.
async function loadJobs() {
  try {
    jobs = await askApp('GET', '/jobs');
    errorMessage.hidden = true;
    drawList();
  } catch (error) {
    showError(error);
  }
}

function showError(error) {
  errorMessage.textContent = error.message;
  errorMessage.hidden = false;
}

// ---------- The job list ----------

const STATUS_COLORS = {
  'Applying': 'amber',
  'Applied': 'blue',
  'Online test': 'purple',
  'Interview': 'purple',
  'Final round': 'purple',
  'Offer': 'green',
  'Accepted': 'green',
  'Rejected': 'red',
};

function drawList() {
  const shown = jobs.filter(matchesSearch);
  tableRows.replaceChildren(...shown.map(makeRow));

  const isEmpty = shown.length === 0;
  table.hidden = isEmpty;
  emptyMessage.hidden = !isEmpty;
  emptyMessage.textContent = jobs.length > 0 ? 'No jobs match.' : 'No jobs yet. Add one, or paste a link.';
}

// Says if a job fits the search box and the status filter.
function matchesSearch(job) {
  const filter = statusFilter.value;
  if (filter === 'open' && job.closed) return false;
  if (filter !== '' && filter !== 'open' && job.status !== filter) return false;

  const text = [job.company, job.role, job.type, job.location, job.contact, job.notes].join(' ').toLowerCase();
  return text.includes(searchBox.value.toLowerCase());
}

// Makes one row of the table.
function makeRow(job) {
  const row = document.createElement('tr');
  if (job.closed) row.className = 'closed';

  const company = makeCell(job.company);
  company.className = 'company';
  company.title = job.company; // the full name, for when it's cut off

  const deadline = makeCell(deadlineText(job));
  deadline.title = job.deadline; // the date shows when you point at it
  deadline.className = 'due ' + deadlineColor(job);

  const status = document.createElement('td');
  status.append(makeStatusPicker(job));

  const fit = document.createElement('td');
  fit.append(makeFitBox(job));

  const type = makeCell(job.type);
  type.className = 'type ' + typeColor(job.type);

  const links = document.createElement('td');
  addLink(links, 'Job', job.job_url);
  addLink(links, 'Company', job.company_url);

  const editButton = document.createElement('button');
  editButton.textContent = 'Edit';
  editButton.onclick = () => openForm(job, job.id);
  const edit = document.createElement('td');
  edit.append(editButton);

  row.append(company, makeCell(job.role, job.pay), deadline, status, fit, type, makeCell(job.location), links, edit);
  return row;
}

// Makes a table cell with a line of text. Smaller text can go under it.
function makeCell(text, smallText = '') {
  const small = document.createElement('small');
  small.textContent = smallText;
  const cell = document.createElement('td');
  cell.append(text, small);
  return cell;
}

function addLink(cell, name, address) {
  const isWebAddress = /^https?:\/\//.test(address);
  if (!isWebAddress) return;

  const link = document.createElement('a');
  link.textContent = name;
  link.href = address;
  link.target = '_blank';
  link.rel = 'noopener noreferrer';
  cell.append(link);
}

// Makes the status menu in a row. Picking a status saves it right away.
function makeStatusPicker(job) {
  const picker = document.createElement('select');
  picker.className = STATUS_COLORS[job.status] || 'grey';
  picker.ariaLabel = 'Status of ' + job.company;
  fillStatusMenu(picker, job.status);
  picker.value = job.status;
  picker.onchange = async () => {
    try {
      await askApp('PATCH', '/jobs/' + job.id, { status: picker.value });
      loadJobs();
    } catch (error) {
      showError(error);
    }
  };
  return picker;
}

// Makes the box for the fit score in a row. Changing the score saves it right away.
function makeFitBox(job) {
  const box = document.createElement('input');
  box.type = 'number';
  box.min = 1;
  box.max = 100;
  box.placeholder = '–';
  box.className = 'fit ' + fitColor(job.fit);
  box.ariaLabel = 'Fit of ' + job.company + ', from 1 to 100';
  box.value = job.fit;
  box.onchange = async () => {
    if (!box.reportValidity()) return; // the browser says what is wrong with the number
    try {
      await askApp('PATCH', '/jobs/' + job.id, { fit: box.value });
      loadJobs();
    } catch (error) {
      showError(error);
    }
  };
  return box;
}

// Green is a good fit, amber is in the middle, red is low.
function fitColor(fit) {
  const score = Number(fit);
  if (!score) return 'grey';
  if (score >= 70) return 'green';
  if (score >= 40) return 'amber';
  return 'red';
}

// Your own labels all get the same color.
function typeColor(type) {
  if (type === 'Job') return 'blue';
  if (type === 'Internship') return 'purple';
  return 'teal';
}

// Puts every status in a menu. A status you typed into the CSV yourself is added on top.
function fillStatusMenu(menu, current) {
  menu.replaceChildren();
  if (current && !statuses.includes(current)) {
    menu.append(new Option(current));
  }
  for (const status of statuses) {
    menu.append(new Option(status));
  }
}

// Says how long is left, like "6 days". The date itself is in the form.
function deadlineText(job) {
  const days = job.days_left;
  if (job.deadline === '' || job.closed) return '–';
  if (days === null) return job.deadline; // text that isn't a date
  if (job.overdue) return 'overdue';
  if (days < 0) return 'passed';
  if (days === 0) return 'today';
  if (days === 1) return '1 day';
  return `${days} days`;
}

// Red is missed, amber is within a week, green is later.
function deadlineColor(job) {
  const days = job.days_left;
  if (job.overdue) return 'red';
  if (days === null || job.closed || days < 0) return 'grey';
  if (days <= 7) return 'amber';
  return 'green';
}

// ---------- The add and edit form ----------

// Opens the form. Without an id, saving it adds a new job.
function openForm(job, id = null, note = '') {
  editingId = id;
  editForm.reset();
  fillStatusMenu(editForm.status, job.status);
  for (const box of editForm.elements) {
    if (box.name && job[box.name]) box.value = job[box.name];
  }
  showType(job.type || '');
  valuesBefore = formValues();

  find('h2', editForm).textContent = id ? 'Edit job' : 'Add job';
  find('.note', editForm).textContent = note;
  find('.note', editForm).hidden = note === '';
  find('.danger', editForm).hidden = id === null; // the Delete button
  find('.problem', editForm).textContent = '';
  editBox.showModal();
}

// Sets the type menu. A label of your own is under Other, in the box below the menu.
function showType(type) {
  const isInMenu = ['', 'Job', 'Internship', 'Other'].includes(type);
  typeMenu.value = isInMenu ? type : 'Other';
  editForm.type.value = isInMenu ? '' : type;
  editForm.type.hidden = typeMenu.value !== 'Other';
}

typeMenu.onchange = () => {
  showType(typeMenu.value);
  if (typeMenu.value === 'Other') editForm.type.focus();
};

function formValues() {
  const values = Object.fromEntries(new FormData(editForm));
  const ownLabel = values.type.trim();
  values.type = ownLabel || typeMenu.value; // Other without a label is saved as "Other"
  return values;
}

// Returns only the values that are different from when the form opened.
function changedValues() {
  const changed = {};
  for (const [name, value] of Object.entries(formValues())) {
    if (value !== valuesBefore[name]) changed[name] = value;
  }
  return changed;
}

async function saveForm() {
  if (editingId === null) {
    await askApp('POST', '/jobs', formValues());
    return;
  }
  const changed = changedValues();
  if (Object.keys(changed).length > 0) {
    await askApp('PATCH', '/jobs/' + editingId, changed);
  }
}

editForm.onsubmit = async (event) => {
  event.preventDefault(); // stay on this page
  try {
    await saveForm();
    editBox.close();
    loadJobs();
  } catch (error) {
    find('.problem', editForm).textContent = error.message;
  }
};

// The Delete button
find('.danger', editForm).onclick = async () => {
  if (!confirm('Delete this job?')) return;
  try {
    await askApp('DELETE', '/jobs/' + editingId);
    editBox.close();
    loadJobs();
  } catch (error) {
    find('.problem', editForm).textContent = error.message;
  }
};

// ---------- The paste link box ----------

linkForm.onsubmit = async (event) => {
  event.preventDefault(); // stay on this page
  const button = find('.main', linkForm);
  button.disabled = true;
  button.textContent = 'Reading…';

  try {
    const answer = await askApp('POST', '/preview', { url: linkForm.url.value });
    linkBox.close();
    openForm(answer.job, null, answer.note || 'Check these details before you save.');
  } catch (error) {
    find('.problem', linkForm).textContent = error.message;
  }

  button.disabled = false;
  button.textContent = 'Read page';
};

// ---------- Buttons ----------

find('#add').onclick = () => openForm({});

find('#paste').onclick = () => {
  linkForm.reset();
  find('.problem', linkForm).textContent = '';
  linkBox.showModal();
};

for (const button of document.querySelectorAll('.cancel')) {
  button.onclick = () => button.closest('dialog').close();
}

searchBox.oninput = drawList;
statusFilter.onchange = drawList;

// Coming back to this page shows changes made somewhere else, unless you are in the middle of something.
window.addEventListener('focus', () => {
  const isUsingList = tableRows.contains(document.activeElement);
  if (!editBox.open && !isUsingList) loadJobs();
});

// ---------- Start ----------

async function start() {
  try {
    statuses = await askApp('GET', '/statuses');
  } catch (error) {
    showError(error);
    return;
  }
  for (const status of statuses) {
    statusFilter.append(new Option(status));
  }
  loadJobs();
}

start();
