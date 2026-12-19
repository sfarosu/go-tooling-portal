document.addEventListener('DOMContentLoaded', () => {
  const form = document.getElementById('k8s-registry-secret-form');
  const result = document.getElementById('k8s-registry-secret-result');
  const filename = document.getElementById('k8s-registry-secret-filename');
  const download = document.getElementById('k8s-registry-secret-download');

  const updateDownloadState = () => {
    const manifest = result.querySelector('#k8s-registry-secret-result-input');
    download.disabled = !manifest || manifest.value.length === 0;
  };

  document.body.addEventListener('htmx:beforeRequest', (event) => {
    if (event.detail.elt === form) download.disabled = true;
  });
  document.body.addEventListener('htmx:afterSwap', (event) => {
    if (event.detail.target === result) updateDownloadState();
  });

  download.addEventListener('click', () => {
    const manifest = result.querySelector('#k8s-registry-secret-result-input');
    if (!manifest) return;

    const requestedName = filename.value.trim();
    const downloadName = requestedName || 'registry-creds.yaml';
    const blob = new Blob([manifest.value], { type: 'application/yaml;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    link.download = downloadName;
    link.click();
    setTimeout(() => URL.revokeObjectURL(url), 0);
  });

  updateDownloadState();
});
