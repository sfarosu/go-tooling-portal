document.addEventListener('DOMContentLoaded', () => {
  const form = document.getElementById('k8s-kubeconfig-form');
  const result = document.getElementById('k8s-kubeconfig-result');
  const filename = document.getElementById('k8s-kubeconfig-filename');
  const download = document.getElementById('k8s-kubeconfig-download');

  const updateDownloadState = () => {
    const kubeconfig = result.querySelector('#k8s-kubeconfig-result-input');
    download.disabled = !kubeconfig || kubeconfig.value.length === 0;
  };

  document.body.addEventListener('htmx:beforeRequest', (event) => {
    if (event.detail.elt === form) download.disabled = true;
  });
  document.body.addEventListener('htmx:afterSwap', (event) => {
    if (event.detail.target === result) updateDownloadState();
  });

  download.addEventListener('click', () => {
    const kubeconfig = result.querySelector('#k8s-kubeconfig-result-input');
    if (!kubeconfig) return;

    const requestedName = filename.value.trim();
    const downloadName = requestedName || 'kubeconfig.yaml';
    const blob = new Blob([kubeconfig.value], { type: 'application/yaml;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    link.download = downloadName;
    link.click();
    setTimeout(() => URL.revokeObjectURL(url), 0);
  });

  updateDownloadState();
});
