const statusEl = document.getElementById('status');
const enableBtn = document.getElementById('enable');
const subBtn = document.getElementById('subscribe');
const resubBtn = document.getElementById('resubscribe');

const TOPIC = 'tournament:123';

enableBtn.addEventListener('click', async () => {
    try {
        if (isIOS() && !isStandalone()) {
            throw new Error('On iPhone, install to Home Screen first to use notifications.');
        }
        await registerSW();                          // your existing SW registration
        const perm = await requestNotificationPermission();
        if (perm !== 'granted') throw new Error('Permission not granted.');
        statusEl.textContent = 'Notifications enabled';
    } catch (e) {
        statusEl.textContent = e.message;
        console.error(e);
    }
});

subBtn.addEventListener('click', async () => {
    try {
        await subscribeUser([TOPIC]);
        statusEl.textContent = `Subscribed to ${TOPIC}`;
    } catch (e) {
        statusEl.textContent = `Subscribe failed: ${e.message}`;
    }
});

resubBtn.addEventListener('click', async () => {
    try {
        await resubscribe([TOPIC]);
        statusEl.textContent = `Resubscribed to ${TOPIC}`;
    } catch (e) {
        statusEl.textContent = `Resubscribe failed: ${e.message}`;
    }
})

async function getPublicKeyUint8() {
    // for some reason this does not play if I use ES6 syntax `${url}/api/public-key`
    const res = await fetch("https://change-me.dev/api/public-key"); // or your tunnel
    const {publicKey} = await res.json();

    console.log('raw publicKey:', publicKey);           // sanity check
    const key = urlBase64ToUint8Array(publicKey);
    console.log('key.byteLength:', key.byteLength);     // MUST be 65
    if (key.byteLength !== 65) {
        throw new Error(`VAPID public key decoded to ${key.byteLength} bytes (expected 65). Check .env value.`);
    }
    return key;
}

function urlBase64ToUint8Array(base64String) {
    // Convert a base64url string to a Uint8Array
    const padding = '='.repeat((4 - (base64String.length % 4)) % 4);
    const base64 = (base64String + padding).replace(/-/g, '+').replace(/_/g, '/');
    const rawData = atob(base64);
    const outputArray = new Uint8Array(rawData.length);
    for (let i = 0; i < rawData.length; ++i) outputArray[i] = rawData.charCodeAt(i);
    return outputArray;
}

async function registerSW() {
    if (!('serviceWorker' in navigator)) throw new Error('Service Worker not supported');
    return navigator.serviceWorker.register('/sw.js');
}

async function resubscribe(topics = []) {
    const reg = await navigator.serviceWorker.ready;
    const existing = await reg.pushManager.getSubscription();
    if (existing) {
        try {
            await existing.unsubscribe();
        } catch (_) {
        }
    }

    const applicationServerKey = await getPublicKeyUint8();
    const sub = await reg.pushManager.subscribe({userVisibleOnly: true, applicationServerKey});

    await fetch(`https://change-me.dev/api/subscribe`, {
        method: 'POST',
        headers: {'Content-Type': 'application/json'},
        body: JSON.stringify({subscription: sub.toJSON(), topics, userId: 'demo-user-1'})
    });
}

async function subscribeUser(topics = []) {
    const reg = await navigator.serviceWorker.ready;
    const applicationServerKey = await getPublicKeyUint8();

    const sub = await reg.pushManager.subscribe({
        userVisibleOnly: true,
        applicationServerKey
    });

    const res = await fetch(`https://change-me.dev/api/subscribe`, {
        method: 'POST',
        headers: {'Content-Type': 'application/json'},
        body: JSON.stringify({
            subscription: sub.toJSON(),
            topics,
            userId: 'demo-user-1'
        })
    });

    if (!res.ok) throw new Error('Subscribe failed');
}

async function requestNotificationPermission() {
    if (!window.isSecureContext) {
        throw new Error('Needs HTTPS (use ngrok/cloudflared).');
    }
    if (!('Notification' in window)) {
        throw new Error('Notifications API not supported in this browser/context.');
    }

    // If already decided, don’t prompt again.
    if (Notification.permission === 'granted' || Notification.permission === 'denied') {
        return Notification.permission;
    }

    // Safari compatibility: callback-style vs promise-style
    const rp = Notification.requestPermission;
    if (typeof rp !== 'function') {
        throw new Error('requestPermission not available.');
    }
    if (rp.length === 1) {
        // Old Safari: expects a callback
        return await new Promise(resolve => rp(resolve));
    }
    // Modern browsers: returns a Promise
    return await rp();
}

// Optional: iOS PWA requirement check (web push needs installed web app)
function isIOS() {
    return /iPad|iPhone|iPod/.test(navigator.userAgent);
}

function isStandalone() {
    return window.matchMedia('(display-mode: standalone)').matches || window.navigator.standalone === true;
}
