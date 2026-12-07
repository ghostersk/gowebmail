// ── Notes: per-user notes, bodies encrypted at rest server-side ─────────────

let _notes = [];
let _noteId = 0; // 0 = new, unsaved note

async function loadNotes() {
  const r = await api('GET','/notes');
  _notes = r?.notes || [];
  renderNotes();
}

function renderNotes() {
  const list = document.getElementById('notes-list');
  const count = document.getElementById('notes-count');
  if (count) count.textContent = _notes.length ? _notes.length + ' notes' : '';
  if (!list) return;
  if (!_notes.length) {
    list.innerHTML = '<div style="padding:14px;color:var(--text-dim);font-size:12.5px">No notes yet</div>';
    return;
  }
  list.innerHTML = _notes.map(n => `
    <div class="people-row${n.id === _noteId ? ' active' : ''}" onclick="noteOpen(${n.id})">
      <span class="people-row-main">
        <span class="people-row-name">${esc(n.title)}</span>
        <span class="people-row-sub">${rowTime(n.updated_at)}</span>
      </span>
    </div>`).join('');
}

async function noteOpen(id) {
  const r = await api('GET','/notes/' + id);
  if (!r || r.error) { toast(r?.error || 'Failed to open note', 'error'); loadNotes(); return; }
  _noteId = r.id;
  document.getElementById('note-title').value = r.title;
  document.getElementById('note-body').value = r.body;
  noteShowEditor(true);
  renderNotes();
  mobSetView('detail', r.title || 'Note');
}

function noteShowEditor(on) {
  document.getElementById('notes-editor').style.display = on ? 'flex' : 'none';
  document.getElementById('notes-actions').style.display = on ? 'flex' : 'none';
  document.getElementById('notes-empty').style.display = on ? 'none' : '';
}

function noteNew() {
  _noteId = 0;
  document.getElementById('note-title').value = '';
  document.getElementById('note-body').value = '';
  noteShowEditor(true);
  renderNotes();
  mobSetView('detail', 'New note');
  document.getElementById('note-title').focus();
}

async function noteSave() {
  const title = document.getElementById('note-title').value.trim();
  const body = document.getElementById('note-body').value;
  if (!title) { toast('Note needs a title', 'error'); return; }
  const r = _noteId
    ? await api('PUT','/notes/' + _noteId, { title, body })
    : await api('POST','/notes', { title, body });
  if (!r || r.error) { toast(r?.error || 'Save failed', 'error'); return; }
  if (!_noteId) _noteId = r.id;
  toast('Note saved', 'success');
  loadNotes();
}

function noteDelete() {
  if (!_noteId) { toast('No note open', 'error'); return; }
  inlineConfirm('Delete this note? This cannot be undone.', async () => {
    const r = await api('DELETE','/notes/' + _noteId);
    if (!r || r.error) { toast(r?.error || 'Delete failed', 'error'); return; }
    _noteId = 0;
    noteShowEditor(false);
    toast('Note deleted', 'success');
    loadNotes();
  });
}

function noteExport() {
  fetch('/api/notes/export').then(r => r.json()).then(data => {
    const blob = new Blob([JSON.stringify(data, null, 2)], { type: 'application/json' });
    const a = document.createElement('a');
    a.href = URL.createObjectURL(blob);
    a.download = 'notes.json';
    a.click();
    URL.revokeObjectURL(a.href);
  });
}

function noteImportClick() {
  const inp = document.createElement('input');
  inp.type = 'file';
  inp.accept = '.json,application/json';
  inp.onchange = async () => {
    const f = inp.files[0];
    if (!f) return;
    try {
      const r = await api('POST','/notes/import', JSON.parse(await f.text()));
      if (!r || r.error) { toast(r?.error || 'Import failed', 'error'); return; }
      toast('Imported ' + (r.imported || 0) + ' note(s)', 'success');
      loadNotes();
    } catch (e) { toast('Import failed: not a valid notes file', 'error'); }
  };
  inp.click();
}

// openCompose() resets composeAttachments, so the attachment is pushed after it opens.
function noteSendAsEmail() {
  const title = document.getElementById('note-title').value.trim() || 'note';
  const body = document.getElementById('note-body').value;
  openCompose();
  const file = new File([body], sanitizeSubject(title) + '.md', { type: 'text/markdown' });
  composeAttachments.push({ file, name: file.name, size: file.size });
  updateAttachList();
}