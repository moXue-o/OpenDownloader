document.addEventListener('DOMContentLoaded', () => {
  const urlInput = document.getElementById('url-input');
  const addBtn = document.getElementById('add-btn');
  const tasksList = document.getElementById('tasks-list');
  const statusEl = document.getElementById('status');
  const optionsLink = document.getElementById('options');

  function statusToChinese(s) {
    switch (s) {
      case 'pending': return '等待中';
      case 'connecting': return '连接中';
      case 'downloading': return '下载中';
      case 'paused': return '已暂停';
      case 'completed': return '已完成';
      case 'failed': return '失败';
      case 'canceled': return '已取消';
      default: return s;
    }
  }

  function formatSize(bytes) {
    if (bytes <= 0) return '';
    if (bytes < 1024) return bytes + ' B';
    if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + ' KB';
    if (bytes < 1024 * 1024 * 1024) return (bytes / (1024 * 1024)).toFixed(1) + ' MB';
    return (bytes / (1024 * 1024 * 1024)).toFixed(2) + ' GB';
  }

  function formatSpeed(speed) {
    if (speed <= 0) return '';
    if (speed < 1024) return speed + ' B/s';
    if (speed < 1024 * 1024) return (speed / 1024).toFixed(1) + ' KB/s';
    return (speed / (1024 * 1024)).toFixed(2) + ' MB/s';
  }

  function loadTasks() {
    chrome.runtime.sendMessage({ action: 'get_tasks' }, (response) => {
      if (response && response.success) {
        const statusDot = statusEl.querySelector('.status-dot');
        const statusText = statusEl.querySelector('.status-text');
        statusEl.className = 'status connected';
        statusText.textContent = '已连接';
        renderTasks(response.tasks || []);
      } else {
        const statusDot = statusEl.querySelector('.status-dot');
        const statusText = statusEl.querySelector('.status-text');
        statusEl.className = 'status disconnected';
        statusText.textContent = '未连接';
      }
    });
  }

  function renderTasks(tasks) {
    const countEl = document.getElementById('task-count');
    if (countEl) {
      countEl.textContent = tasks.length;
    }

    if (tasks.length === 0) {
      tasksList.innerHTML = `
        <div class="empty">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
            <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"></path>
            <polyline points="7 10 12 15 17 10"></polyline>
            <line x1="12" y1="15" x2="12" y2="3"></line>
          </svg>
          <p>暂无下载任务</p>
        </div>
      `;
      return;
    }

    let html = '';
    tasks.forEach(task => {
      const speedStr = task.status === 'downloading' && task.speed > 0 ? ' ' + formatSpeed(task.speed) : '';
      const sizeStr = task.total_size > 0 ? formatSize(task.total_size) : '';
      const statusCn = statusToChinese(task.status);
      const progress = Math.min(task.progress || 0, 100);

      html += `
        <div class="task-item">
          <div class="task-filename">${escapeHtml(task.file_name || task.url)}</div>
          <div class="task-info">
            <span class="task-status status-${task.status}">${statusCn}</span>
            <span class="task-size">${sizeStr}</span>
            <span class="task-speed">${speedStr}</span>
            <span class="task-progress">${progress}%</span>
          </div>
          <div class="progress-bar">
            <div class="progress-bar-fill" style="width: ${progress}%"></div>
          </div>
        </div>
      `;
    });

    tasksList.innerHTML = html;
  }

  function escapeHtml(text) {
    const div = document.createElement('div');
    div.textContent = text;
    return div.innerHTML;
  }

  addBtn.addEventListener('click', () => {
    const url = urlInput.value.trim();
    if (url) {
      chrome.runtime.sendMessage({
        action: 'add_task',
        url: url,
        filename: ''
      }, (response) => {
        if (response && response.success) {
          urlInput.value = '';
          loadTasks();
        }
      });
    }
  });

  urlInput.addEventListener('keypress', (e) => {
    if (e.key === 'Enter') {
      addBtn.click();
    }
  });

  optionsLink.addEventListener('click', (e) => {
    e.preventDefault();
    chrome.runtime.openOptionsPage();
  });

  loadTasks();
  setInterval(loadTasks, 2000);
});
