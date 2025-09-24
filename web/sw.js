self.addEventListener('push', event => {
    let data = {};
    try { data = event.data.json(); } catch (_) {}

    const title = data.title || 'easycomp';
    const body = data.body || '';
    const payload = data.data || {};

    event.waitUntil(
        self.registration.showNotification(title, {
            body,
            data: payload,          // available in notificationclick
            badge: '/badge.png',    // optional
            icon: '/icon.png'       // optional
        })
    );
});

self.addEventListener('notificationclick', event => {
    event.notification.close();
    const url = (event.notification.data && event.notification.data.url) || '/';
    event.waitUntil(
        clients.matchAll({ type: 'window', includeUncontrolled: true }).then(clientsArr => {
            // focus if already open
            const hadWindow = clientsArr.some(windowClient => {
                if (windowClient.url.includes(location.origin) && 'focus' in windowClient) {
                    windowClient.focus();
                    windowClient.postMessage({ type: 'NOTIF_CLICKED', data: event.notification.data });
                    return true;
                }
                return false;
            });
            if (!hadWindow && clients.openWindow) return clients.openWindow(url);
        })
    );
});
