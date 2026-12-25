(() => {
  if (window.location.search.includes("token=")) {
    window.history.replaceState({}, document.title, "/");
  }

  const statusDot = document.getElementById("statusDot");
  const statusText = document.getElementById("statusText");
  const wakeBtn = document.getElementById("wakeBtn");
  const btnToggleSlides = document.getElementById("btnToggleSlides");
  const modeBtnLabel = document.getElementById("modeBtnLabel");
  const viewHome = document.getElementById("view-home");
  const viewSlides = document.getElementById("view-slides");
  const btnToggleKbd = document.getElementById("btnToggleKbd");
  const btnCloseKbd = document.getElementById("btnCloseKbd");
  const kbdBackdrop = document.getElementById("kbdBackdrop");

  let ws = null;
  let reconnectTimer = null;
  let heartbeatTimer = null;
  let wakeLock = null;
  let inSlidesMode = false;

  function setStatus(state, text) {
    statusDot.className = "led " + state;
    statusText.textContent = text;
  }

  function vibrate(pattern) {
    if (navigator.vibrate) {
      navigator.vibrate(pattern);
    }
  }

  function connect() {
    clearTimeout(reconnectTimer);
    const proto = window.location.protocol === "https:" ? "wss:" : "ws:";
    ws = new WebSocket(`${proto}//${window.location.host}/ws`);

    ws.onopen = () => {
      setStatus("ok", "Conectado");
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
          else vibrate(14);
        }
      } catch (_) {}
    };

    ws.onclose = () => {
      clearInterval(heartbeatTimer);
      setStatus("err", "Reconectando...");
      reconnectTimer = setTimeout(connect, 1500);
    };

    ws.onerror = () => {
      ws.close();
    };
  }

  function send(obj) {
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
    if (wakeLock) {
      await wakeLock.release();
      wakeLock = null;
    } else {
      await requestWakeLock();
    }
  });

  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "visible") {
      requestWakeLock();
      if (!ws || ws.readyState !== WebSocket.OPEN) connect();
    }
  });

  // Switch between Home (D-Pad + Trackpad) and Slides mode
  btnToggleSlides.addEventListener("click", () => {
    inSlidesMode = !inSlidesMode;
    viewHome.classList.toggle("active", !inSlidesMode);
    viewSlides.classList.toggle("active", inSlidesMode);
    btnToggleSlides.classList.toggle("active", inSlidesMode);
    modeBtnLabel.textContent = inSlidesMode ? "Controle" : "Slides";
  });

  // Quick Keyboard & Media drawer
  btnToggleKbd.addEventListener("click", () => {
    kbdBackdrop.classList.remove("hidden");
    document.getElementById("textInput").focus();
  });
  btnCloseKbd.addEventListener("click", () => {
    kbdBackdrop.classList.add("hidden");
  });
  kbdBackdrop.addEventListener("click", (e) => {
    if (e.target === kbdBackdrop) kbdBackdrop.classList.add("hidden");
  });

  // D-Pad directional buttons with hold-to-repeat support
  document.querySelectorAll("[data-repeat-key]").forEach((btn) => {
    const key = btn.dataset.repeatKey;
    let holdTimeout = null;
    let repeatInterval = null;

    const startRepeat = (e) => {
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
    };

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

  // Presentation Timer with silent vibration alerts
  const presets = [5, 10, 15, 20, 30];
  let presetIdx = 2; // 15m
  let remainingSec = presets[presetIdx] * 60;
  let timerInterval = null;
  let alerted5m = false;
  let alerted1m = false;

  const timerDisplay = document.getElementById("timerDisplay");
  const timerToggle = document.getElementById("timerToggle");
  const timerReset = document.getElementById("timerReset");
  const timerPreset = document.getElementById("timerPreset");

  function renderTimer() {
    const m = Math.floor(Math.max(0, remainingSec) / 60);
    const s = Math.max(0, remainingSec) % 60;
    timerDisplay.textContent = `${String(m).padStart(2, "0")}:${String(s).padStart(2, "0")}`;
    timerDisplay.className = "timer-display";
    if (remainingSec === 0) timerDisplay.classList.add("done");
    else if (remainingSec <= 60) timerDisplay.classList.add("warn");
  }

  function resetTimer() {
    clearInterval(timerInterval);
    timerInterval = null;
    timerToggle.textContent = "Iniciar";
    remainingSec = presets[presetIdx] * 60;
    alerted5m = false;
    alerted1m = false;
    renderTimer();
  }

  timerToggle.addEventListener("click", () => {
    if (timerInterval) {
      clearInterval(timerInterval);
      timerInterval = null;
      timerToggle.textContent = "Iniciar";
      return;
    }
    timerToggle.textContent = "Pausar";
    timerInterval = setInterval(() => {
      if (remainingSec > 0) {
        remainingSec--;
        renderTimer();
        if (remainingSec === 300 && !alerted5m) {
          alerted5m = true;
          vibrate([120, 80, 120]);
        } else if (remainingSec === 60 && !alerted1m) {
          alerted1m = true;
          vibrate([200, 100, 200, 100, 200]);
        } else if (remainingSec === 0) {
          vibrate([400, 150, 400]);
          clearInterval(timerInterval);
          timerInterval = null;
          timerToggle.textContent = "Iniciar";
        }
      }
    }, 1000);
  });

  timerReset.addEventListener("click", resetTimer);
  timerPreset.addEventListener("click", () => {
    presetIdx = (presetIdx + 1) % presets.length;
    timerPreset.textContent = presets[presetIdx] + "m";
    resetTimer();
  });

  // Notes drawer
  const notesToggle = document.getElementById("notesToggle");
  const notesDrawer = document.getElementById("notesDrawer");
  const notesArea = document.getElementById("notesArea");
  notesArea.value = localStorage.getItem("ctrlqr_notes") || "";
  notesArea.addEventListener("input", () => {
    localStorage.setItem("ctrlqr_notes", notesArea.value);
  });
  notesToggle.addEventListener("click", () => {
    notesDrawer.classList.toggle("hidden");
  });

  // Trackpad with 60Hz requestAnimationFrame batching
  const pad = document.getElementById("touchpad");
  const sensSlider = document.getElementById("sensSlider");
  let pendingDX = 0;
  let pendingDY = 0;
  let pendingScroll = 0;
  let rafScheduled = false;

  let lastX = 0;
  let lastY = 0;
  let startTime = 0;
  let movedDist = 0;
  let maxTouches = 0;

  function flushMotion() {
    rafScheduled = false;
    const dx = Math.round(pendingDX);
    const dy = Math.round(pendingDY);
    if (dx !== 0 || dy !== 0) {
      pendingDX -= dx;
      pendingDY -= dy;
      send({ t: "m", dx, dy });
    }
    const sc = Math.round(pendingScroll);
    if (sc !== 0) {
      pendingScroll -= sc;
      send({ t: "s", dy: sc });
    }
  }

  function scheduleFlush() {
    if (!rafScheduled) {
      rafScheduled = true;
      requestAnimationFrame(flushMotion);
    }
  }

  pad.addEventListener("touchstart", (e) => {
    e.preventDefault();
    maxTouches = Math.max(maxTouches, e.touches.length);
    if (e.touches.length === 1) {
      startTime = Date.now();
      movedDist = 0;
      lastX = e.touches[0].clientX;
      lastY = e.touches[0].clientY;
    } else if (e.touches.length === 2) {
      lastY = (e.touches[0].clientY + e.touches[1].clientY) / 2;
    }
  }, { passive: false });

  pad.addEventListener("touchmove", (e) => {
    e.preventDefault();
    const sens = parseFloat(sensSlider.value) || 1.8;
    if (e.touches.length === 1 && maxTouches === 1) {
      const x = e.touches[0].clientX;
      const y = e.touches[0].clientY;
      const dx = (x - lastX) * sens;
      const dy = (y - lastY) * sens;
      lastX = x;
      lastY = y;
      movedDist += Math.hypot(dx, dy);
      pendingDX += dx;
      pendingDY += dy;
      scheduleFlush();
    } else if (e.touches.length === 2) {
      const midY = (e.touches[0].clientY + e.touches[1].clientY) / 2;
      const dy = (midY - lastY) * 3.5;
      lastY = midY;
      movedDist += Math.abs(dy);
      pendingScroll += dy;
      scheduleFlush();
    }
  }, { passive: false });

  pad.addEventListener("touchend", (e) => {
    e.preventDefault();
    if (e.touches.length === 0) {
      const dt = Date.now() - startTime;
      if (dt < 230 && movedDist < 14) {
        if (maxTouches === 1) send({ t: "c", b: "left" });
        else if (maxTouches === 2) send({ t: "c", b: "right" });
      }
      maxTouches = 0;
    }
  }, { passive: false });

  document.getElementById("btnLeftClick").addEventListener("click", () => {
    send({ t: "c", b: "left" });
  });
  document.getElementById("btnRightClick").addEventListener("click", () => {
    send({ t: "c", b: "right" });
  });

  // Keyboard form
  const textForm = document.getElementById("textForm");
  const textInput = document.getElementById("textInput");
  textForm.addEventListener("submit", (e) => {
    e.preventDefault();
    const val = textInput.value;
    if (val) {
      send({ t: "txt", v: val });
      textInput.value = "";
    }
  });

  connect();
  requestWakeLock();
})();
