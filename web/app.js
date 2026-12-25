(() => {
  if (window.location.search.includes("token=")) {
    window.history.replaceState({}, document.title, "/");
  }

  const shell = document.getElementById("shell");
  const statusDot = document.getElementById("statusDot");
  const statusText = document.getElementById("statusText");
  const wakeBtn = document.getElementById("wakeBtn");
  const powerBtn = document.getElementById("powerBtn");
  const lockBanner = document.getElementById("lockBanner");
  const shutdownBar = document.getElementById("shutdownBar");
  const shutdownFill = document.getElementById("shutdownFill");
  const shutdownCountdown = document.getElementById("shutdownCountdown");
  const shutdownScreen = document.getElementById("shutdownScreen");

  const navItems = document.querySelectorAll(".nav-item");
  const viewHome = document.getElementById("view-home");
  const viewSlides = document.getElementById("view-slides");
  const btnToggleKbd = document.getElementById("btnToggleKbd");
  const btnCloseKbd = document.getElementById("btnCloseKbd");
  const kbdBackdrop = document.getElementById("kbdBackdrop");

  let ws = null;
  let reconnectTimer = null;
  let heartbeatTimer = null;
  let wakeLock = null;
  let isLocked = false;
  let isShutdown = false;

  function setStatus(state, text) {
    if (isShutdown) return;
    if (isLocked && state === "ok") {
      statusDot.className = "led locked";
      statusText.textContent = "CONGELADO";
      return;
    }
    statusDot.className = "led " + state;
    statusText.textContent = text;
  }

  function vibrate(pattern) {
    try {
      if (navigator.vibrate) {
        navigator.vibrate(pattern);
      }
    } catch (_) {}
  }

  function connect() {
    if (isShutdown) return;
    clearTimeout(reconnectTimer);
    const proto = window.location.protocol === "https:" ? "wss:" : "ws:";
    ws = new WebSocket(`${proto}//${window.location.host}/ws`);

    ws.onopen = () => {
      setStatus("ok", "CONECTADO");
      clearInterval(heartbeatTimer);
      heartbeatTimer = setInterval(() => {
        if (ws && ws.readyState === WebSocket.OPEN) {
          ws.send(JSON.stringify({ t: "ping" }));
        }
      }, 5000);
    };

    ws.onmessage = (ev) => {
      try {
        const msg = JSON.parse(ev.data);
        if (msg.t === "ack") {
          if (msg.a === "slide_next") vibrate(28);
          else if (msg.a === "slide_prev") vibrate([22, 45, 22]);
          else if (msg.a === "drag_start") vibrate(18);
          else if (msg.a === "shutdown") vibrate([80, 60, 140]);
          else vibrate(14);
        }
      } catch (_) {}
    };

    ws.onclose = () => {
      clearInterval(heartbeatTimer);
      if (isShutdown) return;
      setStatus("err", "RECONECTANDO");
      reconnectTimer = setTimeout(connect, 1500);
    };

    ws.onerror = () => {
      ws.close();
    };
  }

  function send(obj, bypassLock = false) {
    if (isShutdown) return;
    if (isLocked && !bypassLock) return;
    if (ws && ws.readyState === WebSocket.OPEN) {
      ws.send(JSON.stringify(obj));
    }
  }

  // Wake Lock API
  async function requestWakeLock() {
    if (!("wakeLock" in navigator)) return;
    try {
      wakeLock = await navigator.wakeLock.request("screen");
      wakeBtn.classList.add("active");
      wakeLock.addEventListener("release", () => {
        wakeBtn.classList.remove("active");
      });
    } catch (_) {}
  }

  wakeBtn.addEventListener("click", async () => {
    if (isLocked || isShutdown) return;
    if (wakeLock) {
      await wakeLock.release();
      wakeLock = null;
    } else {
      await requestWakeLock();
    }
  });

  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "visible" && !isShutdown) {
      requestWakeLock();
      if (!ws || ws.readyState !== WebSocket.OPEN) connect();
    } else {
      cancelHold();
      stopAllRepeats();
      releaseDrag(true);
    }
  });

  window.addEventListener("blur", () => {
    cancelHold();
    stopAllRepeats();
    releaseDrag(true);
  });

  // Power button: 1 short click = freeze/unfreeze | Hold 10s = shutdown PC app
  function setLocked(locked) {
    isLocked = locked;
    shell.classList.toggle("is-locked", isLocked);
    powerBtn.classList.toggle("locked", isLocked);
    lockBanner.classList.toggle("hidden", !isLocked);
    if (isLocked) {
      stopAllRepeats();
      releaseDrag(true);
      kbdBackdrop.classList.add("hidden");
      statusDot.className = "led locked";
      statusText.textContent = "CONGELADO";
    } else {
      const open = ws && ws.readyState === WebSocket.OPEN;
      setStatus(open ? "ok" : "err", open ? "CONECTADO" : "RECONECTANDO");
    }
    vibrate(isLocked ? [20, 40, 20] : 24);
  }

  const HOLD_DURATION_MS = 10000;
  const HOLD_SHOW_DELAY_MS = 350;
  let holdStart = 0;
  let holdRAF = null;
  let holdTriggered = false;
  let holdingNow = false;

  function cancelHold() {
    holdingNow = false;
    cancelAnimationFrame(holdRAF);
    holdRAF = null;
    powerBtn.classList.remove("holding");
    shutdownBar.classList.add("hidden");
    shutdownFill.style.width = "0%";
  }

  function tickHold() {
    if (!holdingNow) return;
    const elapsed = performance.now() - holdStart;
    if (elapsed >= HOLD_SHOW_DELAY_MS) {
      powerBtn.classList.add("holding");
      shutdownBar.classList.remove("hidden");
      const pct = Math.min(100, (elapsed / HOLD_DURATION_MS) * 100);
      const remSec = Math.max(0, Math.ceil((HOLD_DURATION_MS - elapsed) / 1000));
      shutdownFill.style.width = pct.toFixed(1) + "%";
      shutdownCountdown.textContent = remSec + "s";
    }
    if (elapsed >= HOLD_DURATION_MS) {
      holdTriggered = true;
      cancelHold();
      send({ t: "shutdown" }, true);
      isShutdown = true;
      clearTimeout(reconnectTimer);
      clearInterval(heartbeatTimer);
      statusDot.className = "led off";
      statusText.textContent = "ENCERRADO";
      shutdownScreen.classList.remove("hidden");
      return;
    }
    holdRAF = requestAnimationFrame(tickHold);
  }

  powerBtn.addEventListener("pointerdown", (e) => {
    if (isShutdown) return;
    e.preventDefault();
    holdingNow = true;
    holdTriggered = false;
    holdStart = performance.now();
    holdRAF = requestAnimationFrame(tickHold);
  });

  function endPowerPress() {
    if (!holdingNow) return;
    const elapsed = performance.now() - holdStart;
    cancelHold();
    if (!holdTriggered && elapsed < HOLD_SHOW_DELAY_MS) {
      setLocked(!isLocked);
    }
  }

  powerBtn.addEventListener("pointerup", endPowerPress);
  powerBtn.addEventListener("pointercancel", cancelHold);
  powerBtn.addEventListener("pointerleave", () => {
    if (holdingNow) cancelHold();
  });

  // Bottom navigation: Controle | Slides
  navItems.forEach((btn) => {
    btn.addEventListener("click", () => {
      if (isLocked || isShutdown) return;
      const target = btn.dataset.view;
      navItems.forEach((b) => {
        const active = b.dataset.view === target;
        b.classList.toggle("active", active);
        b.setAttribute("aria-selected", active ? "true" : "false");
      });
      viewHome.classList.toggle("active", target === "home");
      viewSlides.classList.toggle("active", target === "slides");
    });
  });

  // Quick Keyboard, Links & System drawer
  const textForm = document.getElementById("textForm");
  const textInput = document.getElementById("textInput");
  const btnOpenLink = document.getElementById("btnOpenLink");

  btnToggleKbd.addEventListener("click", () => {
    if (isLocked || isShutdown) return;
    kbdBackdrop.classList.remove("hidden");
    textInput.focus();
  });
  btnCloseKbd.addEventListener("click", () => kbdBackdrop.classList.add("hidden"));
  kbdBackdrop.addEventListener("click", (e) => {
    if (e.target === kbdBackdrop) kbdBackdrop.classList.add("hidden");
  });

  textForm.addEventListener("submit", (e) => {
    e.preventDefault();
    const val = textInput.value;
    if (val) {
      send({ t: "txt", v: val });
      textInput.value = "";
    }
  });

  btnOpenLink.addEventListener("click", () => {
    const val = textInput.value.trim();
    if (val) {
      send({ t: "url", v: val });
      textInput.value = "";
    }
  });

  // D-Pad directional buttons with hold-to-repeat support
  const repeatStoppers = [];
  function stopAllRepeats() {
    repeatStoppers.forEach((fn) => fn());
  }

  document.querySelectorAll("[data-repeat-key]").forEach((btn) => {
    const key = btn.dataset.repeatKey;
    let holdTimeout = null;
    let repeatInterval = null;

    const startRepeat = (e) => {
      if (isLocked || isShutdown) return;
      e.preventDefault();
      btn.classList.add("pressed");
      send({ t: "k", a: key });
      clearTimeout(holdTimeout);
      clearInterval(repeatInterval);
      holdTimeout = setTimeout(() => {
        repeatInterval = setInterval(() => {
          send({ t: "k", a: key });
        }, 95);
      }, 360);
    };

    const stopRepeat = () => {
      btn.classList.remove("pressed");
      clearTimeout(holdTimeout);
      clearInterval(repeatInterval);
      holdTimeout = null;
      repeatInterval = null;
    };

    repeatStoppers.push(stopRepeat);
    btn.addEventListener("pointerdown", startRepeat);
    btn.addEventListener("pointerup", stopRepeat);
    btn.addEventListener("pointercancel", stopRepeat);
    btn.addEventListener("pointerleave", stopRepeat);
  });

  // Slide buttons & discrete key actions
  document.getElementById("btnSlideNext").addEventListener("click", () => {
    send({ t: "k", a: "slide_next" });
  });
  document.getElementById("btnSlidePrev").addEventListener("click", () => {
    send({ t: "k", a: "slide_prev" });
  });

  document.querySelectorAll("[data-key]").forEach((btn) => {
    btn.addEventListener("click", () => {
      send({ t: "k", a: btn.dataset.key });
    });
  });

  // Trackpad with 5-byte binary frames, zero-backlog coalescing & velocity acceleration
  const pad = document.getElementById("touchpad");
  const padWatermark = document.getElementById("padWatermark");
  const sensSlider = document.getElementById("sensSlider");

  const moveBuf = new ArrayBuffer(5);
  const moveView = new DataView(moveBuf);
  moveView.setUint8(0, 0x01);

  const scrollBuf = new ArrayBuffer(3);
  const scrollView = new DataView(scrollBuf);
  scrollView.setUint8(0, 0x02);

  let pendingDX = 0;
  let pendingDY = 0;
  let pendingScroll = 0;
  let lastSendTime = 0;
  let flushTimer = null;

  let lastX = 0;
  let lastY = 0;
  let startTime = 0;
  let lastTapTime = 0;
  let movedDist = 0;
  let maxTouches = 0;
  let isDragging = false;

  function releaseDrag(bypassLock = false) {
    if (!isDragging) return;
    isDragging = false;
    pad.classList.remove("dragging");
    padWatermark.textContent = "TRACKPAD";
    send({ t: "mu", b: "left" }, bypassLock);
    lastTapTime = 0;
  }

  const MIN_SEND_INTERVAL_MS = 8; // up to ~125Hz, never queues behind Wi-Fi jitter

  function flushMotion() {
    flushTimer = null;
    if (isLocked || isShutdown || !ws || ws.readyState !== WebSocket.OPEN) {
      pendingDX = 0;
      pendingDY = 0;
      pendingScroll = 0;
      return;
    }

    // Backpressure guard: if socket still has unsent bytes, keep coalescing instead of lagging.
    if (ws.bufferedAmount > 0) {
      flushTimer = setTimeout(flushMotion, 6);
      return;
    }

    const dx = Math.trunc(pendingDX);
    const dy = Math.trunc(pendingDY);
    if (dx !== 0 || dy !== 0) {
      pendingDX -= dx;
      pendingDY -= dy;
      moveView.setInt16(1, Math.max(-400, Math.min(400, dx)), false);
      moveView.setInt16(3, Math.max(-400, Math.min(400, dy)), false);
      ws.send(moveBuf);
      lastSendTime = performance.now();
    }

    const sc = Math.trunc(pendingScroll);
    if (sc !== 0) {
      pendingScroll -= sc;
      scrollView.setInt16(1, Math.max(-600, Math.min(600, sc)), false);
      ws.send(scrollBuf);
      lastSendTime = performance.now();
    }
  }

  function scheduleFlush() {
    const now = performance.now();
    const elapsed = now - lastSendTime;
    if (elapsed >= MIN_SEND_INTERVAL_MS && ws && ws.readyState === WebSocket.OPEN && ws.bufferedAmount === 0) {
      if (flushTimer) {
        clearTimeout(flushTimer);
        flushTimer = null;
      }
      flushMotion();
    } else if (!flushTimer) {
      const delay = Math.max(4, MIN_SEND_INTERVAL_MS - elapsed);
      flushTimer = setTimeout(flushMotion, delay);
    }
  }

  pad.addEventListener("touchstart", (e) => {
    if (isLocked || isShutdown) return;
    e.preventDefault();
    maxTouches = Math.max(maxTouches, e.touches.length);
    if (e.touches.length === 1) {
      const now = Date.now();
      startTime = now;
      movedDist = 0;
      pendingDX = 0;
      pendingDY = 0;
      lastX = e.touches[0].clientX;
      lastY = e.touches[0].clientY;

      // Double-tap-and-hold initiates Drag Lock
      if (now - lastTapTime < 260) {
        isDragging = true;
        pad.classList.add("dragging");
        padWatermark.textContent = "ARRASTANDO";
        send({ t: "md", b: "left" });
      }
    } else if (e.touches.length === 2) {
      lastY = (e.touches[0].clientY + e.touches[1].clientY) / 2;
    }
  }, { passive: false });

  pad.addEventListener("touchmove", (e) => {
    if (isLocked || isShutdown) return;
    e.preventDefault();
    const sens = parseFloat(sensSlider.value) || 1.8;
    if (e.touches.length === 1 && maxTouches === 1) {
      const x = e.touches[0].clientX;
      const y = e.touches[0].clientY;
      const rawDX = x - lastX;
      const rawDY = y - lastY;
      lastX = x;
      lastY = y;

      // Subtle precision-touchpad acceleration: slow = accurate, fast = snappy.
      const dist = Math.hypot(rawDX, rawDY);
      const accel = dist > 2 ? Math.min(2.4, 1 + (dist - 2) * 0.06) : 1;
      const dx = rawDX * sens * accel;
      const dy = rawDY * sens * accel;

      movedDist += Math.hypot(dx, dy);
      pendingDX = Math.max(-400, Math.min(400, pendingDX + dx));
      pendingDY = Math.max(-400, Math.min(400, pendingDY + dy));
      scheduleFlush();
    } else if (e.touches.length === 2 && !isDragging) {
      const midY = (e.touches[0].clientY + e.touches[1].clientY) / 2;
      const dy = (midY - lastY) * 3.5;
      lastY = midY;
      movedDist += Math.abs(dy);
      pendingScroll = Math.max(-600, Math.min(600, pendingScroll + dy));
      scheduleFlush();
    }
  }, { passive: false });

  pad.addEventListener("touchend", (e) => {
    e.preventDefault();
    if (e.touches.length === 0) {
      if (isDragging) {
        releaseDrag(true);
      } else {
        const dt = Date.now() - startTime;
        if (dt < 230 && movedDist < 14) {
          if (maxTouches === 1) {
            send({ t: "c", b: "left" });
            lastTapTime = Date.now();
          } else if (maxTouches === 2) {
            send({ t: "c", b: "right" });
          }
        }
      }
      maxTouches = 0;
    }
  }, { passive: false });

  pad.addEventListener("touchcancel", () => {
    releaseDrag(true);
    maxTouches = 0;
  });

  document.getElementById("btnLeftClick").addEventListener("click", () => {
    send({ t: "c", b: "left" });
  });
  document.getElementById("btnRightClick").addEventListener("click", () => {
    send({ t: "c", b: "right" });
  });

  connect();
  requestWakeLock();
})();
