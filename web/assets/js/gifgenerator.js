document.addEventListener('DOMContentLoaded', () => {
  const form = document.getElementById('gif-generator-form');
  const imagesInput = document.getElementById('gif-images');
  const browseButton = document.getElementById('gif-browse-button');
  const dropArea = document.getElementById('gif-drop-area');
  const imageList = document.getElementById('gif-image-list');
  const backgroundInput = document.getElementById('gif-background-color');
  const backgroundButton = document.getElementById('gif-background-color-button');
  const backgroundHint = document.getElementById('gif-background-color-hint');
  const transparentBackgroundInput = document.getElementById('gif-transparent-background');
  const delayInput = document.getElementById('gif-delay-seconds');
  const loopCountInput = document.getElementById('gif-loop-count');
  const fileNameInput = document.getElementById('gif-file-name');
  const submitButton = document.getElementById('gif-generator-submit');
  const uploadStatus = document.getElementById('gif-upload-status');
  const status = document.getElementById('gif-generator-status');
  const downloadArea = document.getElementById('gif-generator-download');
  const previewArea = document.getElementById('gif-preview-area');
  const previewColumn = document.getElementById('gif-preview-column');
  const selectedImagesColumn = document.getElementById('gif-selected-images-column');
  if (!form || !imagesInput || !browseButton || !dropArea || !imageList || !backgroundInput ||
      !backgroundButton || !backgroundHint ||
      !transparentBackgroundInput || !delayInput || !loopCountInput || !fileNameInput || !submitButton ||
      !uploadStatus || !status || !downloadArea || !previewArea || !previewColumn || !selectedImagesColumn) return;

  let selectedImages = [];
  let previewUrls = [];
  let downloadUrl;
  let draggedIndex = null;

  function setStatus(message, className) {
    status.textContent = message;
    status.className = `mt-3 text-center ${className}`;
  }

  function setUploadStatus(message, className) {
    uploadStatus.textContent = message;
    uploadStatus.className = `mt-2 ${className}`;
  }

  function clearPreviews() {
    previewUrls.forEach((url) => URL.revokeObjectURL(url));
    previewUrls = [];
  }

  function clearDownload() {
    downloadArea.replaceChildren();
    previewArea.replaceChildren();
    const empty = document.createElement('div');
    empty.className = 'gif-preview-empty text-light';
    empty.textContent = 'Your generated GIF will appear here.';
    previewArea.append(empty);
    if (downloadUrl) {
      URL.revokeObjectURL(downloadUrl);
      downloadUrl = undefined;
    }
  }

  function makeActionButton(label, disabled, action) {
    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'btn btn-sm btn-outline-light';
    button.textContent = label;
    button.disabled = disabled;
    button.addEventListener('click', action);
    return button;
  }

  function renderImages() {
    imageList.replaceChildren();
    selectedImages.forEach((file, index) => {
      const item = document.createElement('li');
      item.className = 'd-flex align-items-center gap-3 py-2';

      const dragHandle = document.createElement('span');
      dragHandle.className = 'gif-drag-handle text-secondary';
      dragHandle.draggable = true;
      dragHandle.title = `Drag ${file.name} to reorder`;
      dragHandle.setAttribute('role', 'img');
      dragHandle.setAttribute('aria-label', `Drag ${file.name} to reorder`);
      const dragIcon = document.createElement('i');
      dragIcon.className = 'bi bi-grip-vertical fs-5';
      dragIcon.setAttribute('aria-hidden', 'true');
      dragHandle.append(dragIcon);

      const thumbnail = document.createElement('img');
      thumbnail.src = previewUrls[index];
      thumbnail.alt = `Preview of ${file.name}`;
      thumbnail.width = 64;
      thumbnail.height = 64;
      thumbnail.className = 'rounded border border-secondary';
      thumbnail.style.objectFit = 'cover';

      const details = document.createElement('span');
      details.className = 'flex-grow-1 text-break';
      details.textContent = `${index + 1}. ${file.name}`;

      dragHandle.addEventListener('dragstart', (event) => {
        draggedIndex = index;
        if (event.dataTransfer) {
          event.dataTransfer.effectAllowed = 'move';
          event.dataTransfer.setData('text/plain', String(index));
        }
        item.classList.add('opacity-50');
      });
      dragHandle.addEventListener('dragend', () => {
        draggedIndex = null;
        item.classList.remove('opacity-50', 'border-info');
      });
      item.addEventListener('dragover', (event) => {
        if (draggedIndex === null || draggedIndex === index) return;
        event.preventDefault();
        if (event.dataTransfer) event.dataTransfer.dropEffect = 'move';
        item.classList.add('border-info');
      });
      item.addEventListener('dragleave', (event) => {
        if (event.relatedTarget instanceof Node && item.contains(event.relatedTarget)) return;
        item.classList.remove('border-info');
      });
      item.addEventListener('drop', (event) => {
        if (draggedIndex === null) return;
        event.preventDefault();
        const fromIndex = draggedIndex;
        const rect = item.getBoundingClientRect();
        const insertIndex = index + (event.clientY > rect.top + rect.height / 2 ? 1 : 0);
        draggedIndex = null;
        item.classList.remove('border-info');
        moveImage(fromIndex, insertIndex);
      });

      const controls = document.createElement('span');
      controls.className = 'd-flex gap-2';
      const removeButton = makeActionButton('', false, () => removeImage(index));
      removeButton.classList.replace('btn-outline-light', 'btn-outline-danger');
      removeButton.setAttribute('aria-label', `Remove ${file.name}`);
      removeButton.title = `Remove ${file.name}`;
      const removeIcon = document.createElement('i');
      removeIcon.className = 'bi bi-trash';
      removeIcon.setAttribute('aria-hidden', 'true');
      removeButton.append(removeIcon);
      controls.append(removeButton);
      item.append(dragHandle, thumbnail, details, controls);
      imageList.append(item);
    });
    submitButton.hidden = selectedImages.length < 2;
    previewColumn.hidden = selectedImages.length < 2;
    selectedImagesColumn.hidden = selectedImages.length === 0;
  }

  function moveImage(fromIndex, insertIndex) {
    if (fromIndex < 0 || fromIndex >= selectedImages.length ||
        insertIndex < 0 || insertIndex > selectedImages.length) return;

    const targetIndex = fromIndex < insertIndex ? insertIndex - 1 : insertIndex;
    if (targetIndex === fromIndex) return;
    const [image] = selectedImages.splice(fromIndex, 1);
    const [previewUrl] = previewUrls.splice(fromIndex, 1);
    selectedImages.splice(targetIndex, 0, image);
    previewUrls.splice(targetIndex, 0, previewUrl);
    clearDownload();
    renderImages();
    setUploadStatus('Image order updated.', 'text-light');
  }

  function removeImage(index) {
    URL.revokeObjectURL(previewUrls[index]);
    selectedImages.splice(index, 1);
    previewUrls.splice(index, 1);
    clearDownload();
    renderImages();
    setUploadStatus(`${selectedImages.length} image${selectedImages.length === 1 ? '' : 's'} selected.`, 'text-light');
  }

  function selectImages(files) {
    if (files.length === 0) return;
    if (files.length < 2) {
      setUploadStatus('Choose at least 2 images.', 'text-danger');
      return;
    }
    if (files.length > 15) {
      setUploadStatus('Choose no more than 15 images.', 'text-danger');
      return;
    }
    if (files.some((file) => !['image/jpeg', 'image/png'].includes(file.type) &&
        !/\.(jpe?g|png)$/i.test(file.name))) {
      setUploadStatus('Choose only JPEG or PNG images.', 'text-danger');
      return;
    }
    const totalSize = files.reduce((size, file) => size + file.size, 0);
    if (totalSize > 150 * 1024 * 1024) {
      setUploadStatus('The combined image size must not exceed 150 MiB.', 'text-danger');
      return;
    }

    clearPreviews();
    clearDownload();
    selectedImages = files;
    previewUrls = selectedImages.map((file) => URL.createObjectURL(file));
    renderImages();
    setUploadStatus(`${selectedImages.length} image${selectedImages.length === 1 ? '' : 's'} selected.`, 'text-light');
  }

  [backgroundInput, delayInput, loopCountInput, fileNameInput].forEach((input) => {
    input.addEventListener('change', clearDownload);
  });
  function updateBackgroundColorAvailability() {
    const transparent = transparentBackgroundInput.checked;
    backgroundInput.disabled = transparent;
    backgroundButton.disabled = transparent;
    backgroundHint.hidden = !transparent;
  }

  transparentBackgroundInput.addEventListener('change', () => {
    updateBackgroundColorAvailability();
    clearDownload();
  });
  backgroundButton.addEventListener('click', () => backgroundInput.click());
  updateBackgroundColorAvailability();

  imagesInput.addEventListener('change', () => {
    const files = Array.from(imagesInput.files || []);
    imagesInput.value = '';
    selectImages(files);
  });
  browseButton.addEventListener('click', () => imagesInput.click());

  function clearDragHighlight() {
    dropArea.classList.remove('border-info', 'bg-info', 'bg-opacity-10');
  }

  dropArea.addEventListener('dragover', (event) => {
    event.preventDefault();
    if (event.dataTransfer) event.dataTransfer.dropEffect = 'copy';
    dropArea.classList.add('border-info', 'bg-info', 'bg-opacity-10');
  });
  dropArea.addEventListener('dragleave', (event) => {
    if (event.relatedTarget instanceof Node && dropArea.contains(event.relatedTarget)) return;
    clearDragHighlight();
  });
  dropArea.addEventListener('drop', (event) => {
    event.preventDefault();
    clearDragHighlight();
    selectImages(Array.from(event.dataTransfer?.files || []));
  });

  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    if (selectedImages.length < 2 || selectedImages.length > 15) {
      setUploadStatus('Choose between 2 and 15 images.', 'text-danger');
      return;
    }
    const totalSize = selectedImages.reduce((size, file) => size + file.size, 0);
    if (totalSize > 150 * 1024 * 1024) {
      setUploadStatus('The combined image size must not exceed 150 MiB.', 'text-danger');
      return;
    }
    const baseName = fileNameInput.value.trim().replace(/\.gif$/i, '').trim();
    if (!baseName || /[\\/:*?"<>|\u0000-\u001f]/.test(baseName) || /[. ]$/.test(baseName)) {
      setStatus('Enter a valid file name without path separators or reserved characters.', 'text-danger');
      fileNameInput.focus();
      return;
    }

    submitButton.disabled = true;
    setStatus('Generating GIF...', 'text-light');
    clearDownload();

    const payload = new FormData();
    payload.append('delaySeconds', delayInput.value);
    payload.append('backgroundColor', backgroundInput.value);
    payload.append('transparentBackground', String(transparentBackgroundInput.checked));
    payload.append('loopCount', loopCountInput.value);
    selectedImages.forEach((file) => payload.append('images', file, file.name));

    try {
      const response = await fetch(form.action, {
        method: 'POST',
        body: payload,
        headers: { Accept: 'image/gif' },
      });

      if (!response.ok) {
        const body = await response.text();
        let message = body.trim();
        try {
          const error = JSON.parse(body);
          message = error.detail || error.title || message;
        } catch {
          // Keep the plain-text response.
        }
        throw new Error(message || `Request failed with status ${response.status}.`);
      }

      const gif = await response.blob();
      downloadUrl = URL.createObjectURL(gif);
      const link = document.createElement('a');
      link.href = downloadUrl;
      link.download = `${baseName}.gif`;
      link.textContent = `Download ${baseName}.gif`;
      link.className = 'btn btn-graphite';
      const preview = document.createElement('img');
      preview.src = downloadUrl;
      preview.alt = `Preview of ${baseName}.gif`;
      preview.className = 'gif-result-preview rounded';
      downloadArea.append(link);
      previewArea.replaceChildren(preview);
      setStatus('', '');
    } catch (error) {
      setStatus(`GIF generation failed: ${error.message}`, 'text-danger');
    } finally {
      submitButton.disabled = false;
    }
  });

  window.addEventListener('pagehide', () => {
    clearPreviews();
    if (downloadUrl) URL.revokeObjectURL(downloadUrl);
  });
});
