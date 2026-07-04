document.addEventListener('click', (e) => {
  const link = e.target.closest('a');
  if (link && link.href) {
    const url = link.href;
    const ext = url.split('.').pop().toLowerCase();
    
    const downloadExtensions = ['zip', 'rar', '7z', 'tar', 'gz', 'bz2',
      'exe', 'msi', 'dmg', 'apk',
      'pdf', 'doc', 'docx', 'xls', 'xlsx', 'ppt', 'pptx',
      'mp4', 'mkv', 'avi', 'mov', 'wmv',
      'mp3', 'wav', 'flac', 'aac',
      'jpg', 'jpeg', 'png', 'gif', 'bmp', 'svg',
      'iso', 'img', 'bin',
      'torrent', 'magnet'];
    
    if (downloadExtensions.includes(ext)) {
      e.preventDefault();
      
      chrome.runtime.sendMessage({
        action: 'add_task',
        url: url,
        filename: link.download || url.split('/').pop()
      }, (response) => {
        if (response && response.success) {
          showToast('已添加到 OpenDownloader');
        }
      });
    }
  }
});

function showToast(message) {
  const toast = document.createElement('div');
  toast.style.cssText = `
    position: fixed;
    top: 20px;
    right: 20px;
    background: #10B981;
    color: white;
    padding: 12px 24px;
    border-radius: 8px;
    font-family: sans-serif;
    font-size: 14px;
    z-index: 9999;
    box-shadow: 0 4px 6px rgba(0,0,0,0.1);
    animation: slideIn 0.3s ease-out;
  `;
  toast.textContent = message;
  
  const style = document.createElement('style');
  style.textContent = `
    @keyframes slideIn {
      from { transform: translateX(100%); opacity: 0; }
      to { transform: translateX(0); opacity: 1; }
    }
  `;
  
  document.head.appendChild(style);
  document.body.appendChild(toast);
  
  setTimeout(() => {
    toast.remove();
    style.remove();
  }, 3000);
}