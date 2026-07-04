const API_BASE = 'http://127.0.0.1:18080/api';

async function apiRequest(path, options = {}) {
  try {
    const res = await fetch(API_BASE + path, {
      ...options,
      headers: {
        'Content-Type': 'application/json',
        ...(options.headers || {})
      }
    });
    return await res.json();
  } catch (e) {
    console.error('API request failed:', e);
    return null;
  }
}

async function addDownloadTask(url, filename) {
  const data = { url };
  if (filename) {
    data.file_name = filename;
  }
  const result = await apiRequest('/add_task', {
    method: 'POST',
    body: JSON.stringify(data)
  });
  if (result && result.success) {
    console.log('Task added:', result.task_id);
  }
  return result;
}

chrome.downloads.onCreated.addListener((downloadItem) => {
  if (downloadItem.url && downloadItem.url.startsWith('http')) {
    addDownloadTask(downloadItem.url, downloadItem.filename);
    chrome.downloads.cancel(downloadItem.id);
  }
});

chrome.contextMenus.create({
  id: 'opendownloader-download',
  title: '用 OpenDownloader 下载',
  contexts: ['link'],
  onclick: (info) => {
    if (info.linkUrl) {
      addDownloadTask(info.linkUrl);
    }
  }
});

chrome.runtime.onMessage.addListener((message, sender, sendResponse) => {
  switch (message.action) {
    case 'add_task':
      addDownloadTask(message.url, message.filename).then(result => {
        sendResponse(result || { success: false });
      });
      return true;
    case 'get_tasks':
      apiRequest('/tasks').then(result => {
        sendResponse(result || { success: false, tasks: [] });
      });
      return true;
    case 'cancel_task':
      apiRequest('/cancel', {
        method: 'POST',
        body: JSON.stringify({ id: message.taskId })
      }).then(result => {
        sendResponse(result || { success: false });
      });
      return true;
  }
});
