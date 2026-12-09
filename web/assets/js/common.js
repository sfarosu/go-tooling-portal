function initActiveToolLink(navbar = document) {
  const currentPath = window.location.pathname;
  navbar.querySelectorAll('.dropdown-menu a.dropdown-item[href]').forEach(link => {
    const isCurrentPage = new URL(link.href, window.location.href).pathname === currentPath;
    link.classList.toggle('active', isCurrentPage);
    if (isCurrentPage) {
      link.setAttribute('aria-current', 'page');
    } else {
      link.removeAttribute('aria-current');
    }
  });
}

function setupNavbarActiveLinkInit() {
  if (!document.body) return;

  document.body.addEventListener('htmx:afterSwap', event => {
    const target = event.detail.target;
    if (target.querySelector('.dropdown-menu')) {
      initActiveToolLink(target);
    }
  });
}

function togglePasswordVisibility(passwordInputId, iconId) {
  const passwordInput = document.getElementById(passwordInputId);
  const icon = document.getElementById(iconId);
  if (!passwordInput) return;

  const isVisible = passwordInput.type === 'text';
  passwordInput.type = isVisible ? 'password' : 'text';
  if (icon) {
    icon.className = isVisible ? 'bi bi-eye-slash' : 'bi bi-eye';
  }
}

async function copyToClipboard(elemId) {
  try {
    const element = document.getElementById(elemId);
    if (!element) {
      console.warn(`Element with id="${elemId}" not found.`);
      return;
    }

    const tag = element.tagName.toUpperCase();
    const text = (tag === 'INPUT' || tag === 'TEXTAREA')
      ? element.value
      : element.innerText || element.textContent;

    await navigator.clipboard.writeText(text);
    element.classList.add('copied-highlight');
    setTimeout(() => {
      element.classList.remove('copied-highlight');
    }, 700);
  } catch (err) {
    console.error('Failed to copy text: ', err);
  }
}

function initBootstrapTooltips() {
  const tooltipTriggerList = [].slice.call(document.querySelectorAll('[data-bs-toggle="tooltip"]'));
  tooltipTriggerList.forEach(tooltipTriggerEl => {
    new bootstrap.Tooltip(tooltipTriggerEl);
  });
}

function toggleForms(selectElementId, optionValues, formGroupIds) {
  var selectElement = document.getElementById(selectElementId);

  formGroupIds.forEach(function(formGroupId) {
    document.getElementById(formGroupId).classList.add('d-none');
  });

  var selectedIndex = optionValues.indexOf(selectElement.value);
  if (selectedIndex !== -1) {
    document.getElementById(formGroupIds[selectedIndex]).classList.remove('d-none');
  }
}

document.addEventListener('DOMContentLoaded', () => {
  initBootstrapTooltips();
  setupNavbarActiveLinkInit();
});
