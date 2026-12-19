document.addEventListener('DOMContentLoaded', () => {
  const form = document.getElementById('jsonpretty-form');
  const result = document.getElementById('jsonpretty-result');
  const filename = document.getElementById('jsonpretty-output-filename');
  const download = document.getElementById('jsonpretty-download');

  const updateDownloadState = () => {
    const output = result.querySelector('#jsonpretty-result-input');
    download.disabled = !output || output.value.length === 0;
  };

  document.body.addEventListener('htmx:beforeRequest', (event) => {
    if (event.detail.elt === form) download.disabled = true;
  });
  document.body.addEventListener('htmx:afterSwap', (event) => {
    if (event.detail.target === result) updateDownloadState();
  });

  download.addEventListener('click', () => {
    const output = result.querySelector('#jsonpretty-result-input');
    if (!output) return;

    const requestedName = filename.value.trim();
    const downloadName = requestedName || 'generated.json';
    const blob = new Blob([output.value], { type: 'application/json;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    link.download = downloadName;
    link.click();
    setTimeout(() => URL.revokeObjectURL(url), 0);
  });

  updateDownloadState();
});
