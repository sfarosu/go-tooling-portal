document.addEventListener('DOMContentLoaded', () => {
  const fileInput = document.getElementById('epub-file');
  const coverInput = document.getElementById('epub-cover');
  const coverBrowse = document.getElementById('epub-cover-browse');
  const coverName = document.getElementById('epub-cover-name');
  const browse = document.getElementById('epub-browse');
  const dropArea = document.getElementById('epub-drop-area');
  const editor = document.getElementById('epub-editor');
  const status = document.getElementById('epub-status');
  const editStatus = document.getElementById('epub-edit-status');
  const download = document.getElementById('epub-download');
  const reader = document.getElementById('epub-reader');
  const coverPageImage = document.getElementById('epub-cover-page-image');
  const coverPageEmpty = document.getElementById('epub-cover-page-empty');
  const previous = document.getElementById('epub-previous');
  const next = document.getElementById('epub-next');
  const fields = ['title', 'author', 'description', 'language', 'publisher'];
  let book;
  let activeBook;
  let rendition;
  let editedBlob;
  let editedKey;
  let editPromise;
  let editPromiseKey;
  let previewTimer;
  let originalCoverDataURL = '';
  let coverArtworkURL;
  let previewSequence = 0;
  let inspectionSequence = 0;

  const showError = (message) => { status.textContent = message; status.className = 'mt-2 text-danger'; };
  const showEditError = (message) => { editStatus.textContent = message; editStatus.className = 'mt-2 text-danger'; };
  const clearEditStatus = () => { editStatus.textContent = ''; editStatus.className = 'mt-2'; };
  const showCoverArtwork = (src) => {
    if (coverArtworkURL) URL.revokeObjectURL(coverArtworkURL);
    coverArtworkURL = src?.startsWith('blob:') ? src : undefined;
    coverPageImage.src = src || '';
    coverPageImage.hidden = !src;
    coverPageEmpty.hidden = Boolean(src);
  };
  const responseError = async (response) => {
    const body = await response.text();
    try {
      const error = JSON.parse(body);
      return error.detail || error.title || body;
    } catch (_) {
      return body || `Request failed (${response.status}).`;
    }
  };
  const currentKey = () => JSON.stringify({
    name: book?.name,
    size: book?.size,
    modified: book?.lastModified,
    values: fields.map((field) => document.getElementById(`epub-${field}`).value),
    cover: coverInput.files[0] ? [coverInput.files[0].name, coverInput.files[0].size, coverInput.files[0].lastModified] : null,
  });
  const makeEditForm = () => {
    const form = new FormData();
    form.append('book', book);
    fields.forEach((field) => form.append(field, document.getElementById(`epub-${field}`).value));
    if (coverInput.files[0]) form.append('cover', coverInput.files[0]);
    return form;
  };
  const getEditedEPUB = async () => {
    const key = currentKey();
    if (editedBlob && editedKey === key) return editedBlob;
    if (editPromise && editPromiseKey === key) return editPromise;
    editPromiseKey = key;
    editPromise = (async () => {
      const response = await fetch('/api/epubmetadata/edit', { method: 'POST', body: makeEditForm() });
      if (!response.ok) throw new Error(await responseError(response));
      const result = await response.blob();
      if (currentKey() === key) {
        editedBlob = result;
        editedKey = key;
      }
      return result;
    })();
    try {
      return await editPromise;
    } finally {
      if (editPromiseKey === key) {
        editPromise = undefined;
        editPromiseKey = undefined;
      }
    }
  };
  const destroyReader = () => {
    if (activeBook) activeBook.destroy();
    activeBook = undefined;
    rendition = undefined;
    reader.replaceChildren();
    previous.disabled = true;
    next.disabled = true;
  };
  const renderBook = async (source, sequence) => {
    if (sequence !== previewSequence) return;
    destroyReader();
    const data = await source.arrayBuffer();
    if (sequence !== previewSequence) return;
    const openedBook = window.ePub(data);
    const openedRendition = openedBook.renderTo(reader, {
      width: '100%',
      height: '540px',
      flow: 'paginated',
      spread: 'none',
      allowScriptedContent: false,
    });
    activeBook = openedBook;
    rendition = openedRendition;
    await openedRendition.display();
    if (sequence !== previewSequence) {
      openedBook.destroy();
      return;
    }
    previous.disabled = false;
    next.disabled = false;
  };
  const refreshPreview = async (sequence) => {
    if (!book || sequence !== previewSequence) return;
    editStatus.textContent = 'Updating preview…';
    editStatus.className = 'mt-2 text-light';
    try {
      const edited = await getEditedEPUB();
      if (sequence !== previewSequence) return;
      await renderBook(edited, sequence);
      if (sequence === previewSequence) {
        editStatus.textContent = 'Preview updated.';
        editStatus.className = 'mt-2 text-light';
      }
    } catch (error) {
      if (sequence === previewSequence) {
        destroyReader();
        showEditError(error.message || 'Could not update preview.');
      }
    }
  };
  const schedulePreview = () => {
    if (!book) return;
    clearTimeout(previewTimer);
    const sequence = ++previewSequence;
    previewTimer = setTimeout(() => refreshPreview(sequence), 700);
  };

  fields.forEach((field) => document.getElementById(`epub-${field}`).addEventListener('input', schedulePreview));
  browse.addEventListener('click', () => fileInput.click());
  coverBrowse.addEventListener('click', () => coverInput.click());
  async function inspectBook(selectedBook) {
    if (!selectedBook) return;
    const inspection = ++inspectionSequence;
    book = selectedBook;
    ++previewSequence;
    clearTimeout(previewTimer);
    destroyReader();
    editedBlob = undefined;
    editedKey = undefined;
    originalCoverDataURL = '';
    showCoverArtwork('');
    download.disabled = true;
    editor.hidden = true;
    document.getElementById('epub-file-name').textContent = '';
    document.getElementById('epub-file-size').textContent = '';
    document.getElementById('epub-file-version').textContent = '';
    clearEditStatus();
    coverInput.value = '';
    coverName.textContent = 'No replacement selected';
    if (!book.name.toLowerCase().endsWith('.epub') || book.size > 100 * 1024 * 1024) { showError('Choose an EPUB file no larger than 100 MiB.'); return; }
    status.textContent = 'Inspecting EPUB…'; status.className = 'mt-2 text-light';
    const form = new FormData(); form.append('book', selectedBook);
    try {
      const response = await fetch('/api/epubmetadata/inspect', { method: 'POST', body: form });
      if (inspection !== inspectionSequence) return;
      if (!response.ok) throw new Error(await responseError(response));
      const data = await response.json();
      if (inspection !== inspectionSequence) return;
      coverInput.accept = data.coverType || 'image/jpeg,image/png';
      originalCoverDataURL = data.coverData ? `data:${data.coverType || 'image/jpeg'};base64,${data.coverData}` : '';
      showCoverArtwork(originalCoverDataURL);
      fields.forEach((field) => { document.getElementById(`epub-${field}`).value = data[field] || ''; });
      editor.hidden = false;
      document.getElementById('epub-file-name').textContent = book.name;
      document.getElementById('epub-file-size').textContent = formatFileSize(book.size);
      document.getElementById('epub-file-version').textContent = data.epubVersion || 'Not specified';
      const sequence = ++previewSequence;
      download.disabled = false;
      try {
        await renderBook(book, sequence);
      } catch (error) {
        if (inspection !== inspectionSequence || sequence !== previewSequence) return;
        destroyReader();
        showEditError(error.message || 'Could not render EPUB preview.');
      }
      if (inspection !== inspectionSequence) return;
      status.textContent = 'EPUB loaded successfully.'; status.className = 'mt-2 text-light';
    } catch (error) {
      if (inspection !== inspectionSequence) return;
      showError(error.message || 'Could not inspect EPUB.');
      destroyReader();
    }
  }
  fileInput.addEventListener('change', () => inspectBook(fileInput.files[0]));
  dropArea.addEventListener('dragover', (event) => {
    event.preventDefault();
    if (event.dataTransfer) event.dataTransfer.dropEffect = 'copy';
    dropArea.classList.add('border', 'border-info', 'bg-info', 'bg-opacity-10');
  });
  dropArea.addEventListener('dragleave', (event) => {
    if (event.relatedTarget instanceof Node && dropArea.contains(event.relatedTarget)) return;
    dropArea.classList.remove('border', 'border-info', 'bg-info', 'bg-opacity-10');
  });
  dropArea.addEventListener('drop', (event) => {
    event.preventDefault();
    dropArea.classList.remove('border', 'border-info', 'bg-info', 'bg-opacity-10');
    const files = Array.from(event.dataTransfer?.files || []);
    if (files.length !== 1) { showError('Drop one EPUB file at a time.'); return; }
    inspectBook(files[0]);
  });
  function formatFileSize(size) {
    if (size < 1024 * 1024) return `${(size / 1024).toFixed(1)} KiB`;
    return `${(size / (1024 * 1024)).toFixed(1)} MiB`;
  }
  coverInput.addEventListener('change', () => {
    const file = coverInput.files[0];
    if (!file) return;
    if (!['image/jpeg', 'image/png'].includes(file.type)) {
      showEditError('Cover image must be JPEG or PNG.');
      coverInput.value = '';
      coverName.textContent = 'No replacement selected';
      showCoverArtwork(originalCoverDataURL);
      schedulePreview();
      return;
    }
    coverName.textContent = file.name;
    showCoverArtwork(URL.createObjectURL(file));
    schedulePreview();
  });
  previous.addEventListener('click', () => rendition?.prev());
  next.addEventListener('click', () => rendition?.next());
  download.addEventListener('click', async () => {
    if (!book) return;
    const bookName = book.name;
    clearTimeout(previewTimer);
    const sequence = ++previewSequence;
    download.disabled = true;
    editStatus.textContent = 'Preparing edited EPUB…';
    editStatus.className = 'mt-2 text-light';
    try {
      const edited = await getEditedEPUB();
      let previewError;
      try {
        await renderBook(edited, sequence);
      } catch (error) {
        if (sequence === previewSequence) destroyReader();
        previewError = error.message || 'The EPUB reader could not render this book.';
      }
      const link = document.createElement('a');
      link.href = URL.createObjectURL(edited);
      link.download = `${bookName.replace(/\.epub$/i, '')}-edited.epub`;
      link.click();
      setTimeout(() => URL.revokeObjectURL(link.href), 0);
      if (sequence === previewSequence) {
        if (previewError) {
          showEditError(`Edited EPUB downloaded, but preview failed: ${previewError}`);
        } else {
          editStatus.textContent = 'Edited EPUB downloaded.';
          editStatus.className = 'mt-2 text-light';
        }
      }
    } catch (error) {
      if (sequence === previewSequence) showEditError(error.message || 'Could not edit EPUB.');
    } finally {
      download.disabled = false;
    }
  });
  window.addEventListener('pagehide', () => {
    clearTimeout(previewTimer);
    if (coverArtworkURL) URL.revokeObjectURL(coverArtworkURL);
    destroyReader();
  });
});
