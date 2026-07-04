document.addEventListener('DOMContentLoaded', () => {
  const autoIntercept = document.getElementById('auto-intercept');
  const showNotifications = document.getElementById('show-notifications');
  const extensions = document.getElementById('extensions');
  const saveBtn = document.getElementById('save-btn');
  const resetBtn = document.getElementById('reset-btn');
  const status = document.getElementById('status');

  const defaultExtensions = ['zip', 'rar', '7z', 'tar', 'gz', 'bz2',
    'exe', 'msi', 'dmg', 'apk',
    'pdf', 'doc', 'docx', 'xls', 'xlsx', 'ppt', 'pptx',
    'mp4', 'mkv', 'avi', 'mov', 'wmv',
    'mp3', 'wav', 'flac', 'aac',
    'jpg', 'jpeg', 'png', 'gif', 'bmp', 'svg',
    'iso', 'img', 'bin',
    'torrent', 'magnet'];

  chrome.storage.local.get({
    autoIntercept: true,
    showNotifications: true,
    extensions: defaultExtensions.join('\n')
  }, (result) => {
    autoIntercept.checked = result.autoIntercept;
    showNotifications.checked = result.showNotifications;
    extensions.value = result.extensions;
  });

  saveBtn.addEventListener('click', () => {
    chrome.storage.local.set({
      autoIntercept: autoIntercept.checked,
      showNotifications: showNotifications.checked,
      extensions: extensions.value
    }, () => {
      showStatus('Settings saved');
    });
  });

  resetBtn.addEventListener('click', () => {
    autoIntercept.checked = true;
    showNotifications.checked = true;
    extensions.value = defaultExtensions.join('\n');
    
    chrome.storage.local.set({
      autoIntercept: true,
      showNotifications: true,
      extensions: defaultExtensions.join('\n')
    }, () => {
      showStatus('Settings reset to defaults');
    });
  });

  function showStatus(message) {
    status.textContent = message;
    status.classList.add('show');
    setTimeout(() => {
      status.classList.remove('show');
    }, 2000);
  }
});