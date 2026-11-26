export type BlackHoleMode = "idle" | "swallowing" | "analyzing" | "downloading";

interface DiskParticle {
  angle: number;
  radius: number;
  speed: number;
  charIdx: number;
  alphaBucket: number;
  sizeBucket: number;
}

interface Star {
  x: number;
  y: number;
  phase: number;
  speed: number;
  char: string;
}

interface Comet {
  x: number;
  y: number;
  vx: number;
  vy: number;
  alpha: number;
}

interface SwallowChar {
  char: string;
  angle: number;
  radius: number;
  vr: number;
  va: number;
  alpha: number;
}

interface Shockwave {
  radius: number;
  alpha: number;
  speed: number;
}

interface JetSpark {
  x: number;
  y: number;
  vx: number;
  vy: number;
  alpha: number;
  char: string;
}

const ASCII_GLYPHS = ["@", "%", "#", "*", "+", "=", "-", ":", "."];
const FONT_SIZES = [10, 12, 14];
const ALPHA_LEVELS = [0.28, 0.5, 0.72, 0.92];

export class AsciiBlackHole {
  private canvas: HTMLCanvasElement;
  private ctx: CanvasRenderingContext2D;
  private mode: BlackHoleMode = "idle";
  private particles: DiskParticle[] = [];
  private stars: Star[] = [];
  private comets: Comet[] = [];
  private swallowed: SwallowChar[] = [];
  private shockwaves: Shockwave[] = [];
  private sparks: JetSpark[] = [];
  private rafId = 0;
  private lastTime = 0;
  private lastRenderTime = 0;
  private spinMultiplier = 1;
  private targetSpin = 1;
  private width = 600;
  private height = 280;
  private dpr = 1;
  private pointerX = 0;
  private pointerY = 0;
  private tiltOffset = 0;
  private orbitPhase = 0;
  private paused = false;

  private sprites: HTMLCanvasElement[][][] = [];
  private spriteSize = 20;
  private horizonCache: HTMLCanvasElement | null = null;
  private horizonCacheR = 0;

  constructor(canvas: HTMLCanvasElement) {
    this.canvas = canvas;
    const ctx = canvas.getContext("2d");
    if (!ctx) throw new Error("2D canvas not supported");
    this.ctx = ctx;

    this.buildSprites();
    this.initParticles();
    this.initStars();
    this.resize();
    window.addEventListener("resize", () => this.resize());
    if (this.canvas.parentElement && typeof ResizeObserver !== "undefined") {
      new ResizeObserver(() => this.resize()).observe(this.canvas.parentElement);
    }

    this.canvas.addEventListener("pointermove", (e) => {
      const rect = this.canvas.getBoundingClientRect();
      if (rect.width > 0 && rect.height > 0) {
        this.pointerX = ((e.clientX - rect.left) / rect.width - 0.5) * 2;
        this.pointerY = ((e.clientY - rect.top) / rect.height - 0.5) * 2;
      }
    });
    this.canvas.addEventListener("pointerleave", () => {
      this.pointerX = 0;
      this.pointerY = 0;
    });

    this.lastTime = performance.now();
    this.loop(this.lastTime);
  }

  public setPaused(paused: boolean): void {
    this.paused = paused;
    if (!paused) {
      this.lastTime = performance.now();
      this.lastRenderTime = 0;
    }
  }

  public setMode(mode: BlackHoleMode): void {
    if (this.mode !== mode && mode === "downloading") {
      this.pulseShockwave();
    }
    this.mode = mode;
    switch (mode) {
      case "idle":
        this.targetSpin = 1;
        break;
      case "swallowing":
        this.targetSpin = 2.8;
        break;
      case "analyzing":
        this.targetSpin = 3.6;
        break;
      case "downloading":
        this.targetSpin = 8.2;
        break;
    }
  }

  public pulseShockwave(): void {
    this.shockwaves.push({ radius: 0.18, alpha: 0.78, speed: 0.95 });
  }

  public emitCaptureBurst(): void {
    this.pulseShockwave();
    for (let i = 0; i < 10; i++) {
      const a = (Math.PI * 2 * i) / 10 + Math.random() * 0.3;
      this.swallowed.push({
        char: ASCII_GLYPHS[i % ASCII_GLYPHS.length] ?? "*",
        angle: a,
        radius: 0.95 + Math.random() * 0.15,
        vr: 0.9 + Math.random() * 0.3,
        va: 4.0,
        alpha: 1,
      });
    }
  }

  public swallowText(text: string): void {
    const clean = text.trim().slice(0, 48) || "https://...";
    const baseAngle = Math.PI * 0.5;
    for (let i = 0; i < clean.length; i++) {
      this.swallowed.push({
        char: clean.charAt(i) || "*",
        angle: baseAngle + (i - clean.length / 2) * 0.05,
        radius: 1.08 + i * 0.016,
        vr: 0.76 + Math.random() * 0.28,
        va: 3.6 + Math.random() * 1.8,
        alpha: 1,
      });
    }
    this.pulseShockwave();
    this.setMode("swallowing");
  }

  public resize(): void {
    const rect = this.canvas.parentElement?.getBoundingClientRect();
    const w = Math.max(300, Math.floor(rect?.width ?? 640));
    const h = Math.max(190, Math.min(300, Math.floor(w * 0.42)));
    const dpr = Math.min(window.devicePixelRatio || 1, 1.5);

    // Avoid costly canvas reallocation when size hasn't changed (prevents tab-switch stutter)
    if (this.width === w && this.height === h && this.dpr === dpr) {
      return;
    }

    this.width = w;
    this.height = h;
    this.dpr = dpr;
    this.canvas.width = Math.floor(w * dpr);
    this.canvas.height = Math.floor(h * dpr);
    this.canvas.style.width = `${w}px`;
    this.canvas.style.height = `${h}px`;
    this.ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  }

  private buildSprites(): void {
    const s = this.spriteSize;
    const half = s / 2;
    this.sprites = ASCII_GLYPHS.map((glyph) =>
      FONT_SIZES.map((fontSize) =>
        ALPHA_LEVELS.map((alpha) => {
          const c = document.createElement("canvas");
          c.width = s;
          c.height = s;
          const g = c.getContext("2d")!;
          g.font = `${fontSize}px "JetBrains Mono", "Fira Code", monospace`;
          g.textAlign = "center";
          g.textBaseline = "middle";
          g.fillStyle = `rgba(240, 240, 245, ${alpha})`;
          g.fillText(glyph, half, half);
          return c;
        })
      )
    );
  }

  private getHorizonCache(horizonR: number): HTMLCanvasElement {
    const roundedR = Math.round(horizonR);
    if (this.horizonCache && this.horizonCacheR === roundedR) {
      return this.horizonCache;
    }
    const size = Math.ceil(roundedR * 3.8);
    const half = size / 2;
    const c = document.createElement("canvas");
    c.width = size;
    c.height = size;
    const g = c.getContext("2d")!;

    const glow = g.createRadialGradient(half, half, roundedR * 0.85, half, half, roundedR * 1.75);
    glow.addColorStop(0, "rgba(255, 255, 255, 0.22)");
    glow.addColorStop(0.5, "rgba(255, 255, 255, 0.04)");
    glow.addColorStop(1, "rgba(0, 0, 0, 0)");
    g.fillStyle = glow;
    g.beginPath();
    g.arc(half, half, roundedR * 1.75, 0, Math.PI * 2);
    g.fill();

    this.horizonCache = c;
    this.horizonCacheR = roundedR;
    return c;
  }

  private initParticles(): void {
    const count = 260;
    this.particles = [];
    for (let i = 0; i < count; i++) {
      const t = Math.random();
      const radius = 0.2 + Math.pow(t, 1.35) * 0.85;
      const arm = i % 3;
      const spiralOffset = radius * 5.2 + (arm * Math.PI * 2) / 3;
      const angle = spiralOffset + (Math.random() - 0.5) * (0.45 + radius * 0.9);
      const norm = 1 - (radius - 0.2) / 0.85;
      const charIdx = Math.max(
        0,
        Math.min(ASCII_GLYPHS.length - 1, Math.floor(norm * (ASCII_GLYPHS.length - 1) + Math.random() * 2))
      );
      const alphaBucket = Math.max(0, Math.min(ALPHA_LEVELS.length - 1, Math.floor(norm * ALPHA_LEVELS.length)));
      const sizeBucket = norm > 0.66 ? 2 : norm > 0.33 ? 1 : 0;

      this.particles.push({
        angle,
        radius,
        speed: (0.45 + Math.random() * 0.35) / Math.pow(radius, 0.85),
        charIdx,
        alphaBucket,
        sizeBucket,
      });
    }
  }

  private initStars(): void {
    const chars = [".", ".", "+", "*"];
    this.stars = [];
    for (let i = 0; i < 36; i++) {
      this.stars.push({
        x: Math.random(),
        y: Math.random(),
        phase: Math.random() * Math.PI * 2,
        speed: 0.8 + Math.random() * 1.6,
        char: chars[i % chars.length] ?? ".",
      });
    }
  }

  private loop = (now: number): void => {
    this.rafId = requestAnimationFrame(this.loop);
    if (this.paused || document.hidden) return;

    const minInterval = this.mode === "idle" ? 32 : 22;
    if (now - this.lastRenderTime < minInterval) return;
    this.lastRenderTime = now;

    const dt = Math.min(0.06, (now - this.lastTime) / 1000);
    this.lastTime = now;

    this.spinMultiplier += (this.targetSpin - this.spinMultiplier) * Math.min(1, dt * 4.5);
    this.tiltOffset += (this.pointerX * 0.1 - this.tiltOffset) * Math.min(1, dt * 5);
    this.orbitPhase += dt * 0.35 * this.spinMultiplier;

    this.update(dt);
    this.render(now / 1000);
  };

  private update(dt: number): void {
    for (const p of this.particles) {
      p.angle += p.speed * this.spinMultiplier * dt;
      if (this.mode === "downloading" || this.mode === "swallowing" || this.mode === "analyzing") {
        const pull = this.mode === "downloading" ? 1.9 : 1.05;
        p.radius -= dt * 0.08 * pull;
        if (p.radius < 0.19) {
          p.radius = 0.96 + Math.random() * 0.1;
        }
      }
    }

    for (let i = this.swallowed.length - 1; i >= 0; i--) {
      const s = this.swallowed[i];
      if (!s) continue;
      s.radius -= s.vr * dt;
      s.angle += (s.va / Math.max(0.2, s.radius)) * dt;
      if (s.radius < 0.28) {
        s.alpha = Math.max(0, (s.radius - 0.16) / 0.12);
      }
      if (s.radius <= 0.16) {
        this.swallowed.splice(i, 1);
      }
    }

    for (let i = this.shockwaves.length - 1; i >= 0; i--) {
      const sw = this.shockwaves[i];
      if (!sw) continue;
      sw.radius += sw.speed * dt;
      sw.alpha -= dt * 0.9;
      if (sw.alpha <= 0) {
        this.shockwaves.splice(i, 1);
      }
    }

    // Occasional shooting comet in background
    if (this.comets.length < 2 && Math.random() < 0.025) {
      const fromLeft = Math.random() < 0.5;
      this.comets.push({
        x: fromLeft ? 0.05 : 0.95,
        y: 0.1 + Math.random() * 0.7,
        vx: (fromLeft ? 1 : -1) * (0.28 + Math.random() * 0.2),
        vy: (Math.random() - 0.5) * 0.12,
        alpha: 0.75,
      });
    }
    for (let i = this.comets.length - 1; i >= 0; i--) {
      const cm = this.comets[i];
      if (!cm) continue;
      cm.x += cm.vx * dt;
      cm.y += cm.vy * dt;
      cm.alpha -= dt * 0.45;
      if (cm.alpha <= 0 || cm.x < -0.1 || cm.x > 1.1) {
        this.comets.splice(i, 1);
      }
    }

    if ((this.mode === "downloading" || this.mode === "analyzing") && this.sparks.length < 16 && Math.random() < 0.35) {
      const dir = Math.random() < 0.5 ? -1 : 1;
      this.sparks.push({
        x: (Math.random() - 0.5) * 0.08,
        y: dir * 0.14,
        vx: (Math.random() - 0.5) * 0.16,
        vy: dir * (0.28 + Math.random() * 0.35),
        alpha: 0.85,
        char: Math.random() < 0.5 ? "+" : "*",
      });
    }

    for (let i = this.sparks.length - 1; i >= 0; i--) {
      const sp = this.sparks[i];
      if (!sp) continue;
      sp.x += sp.vx * dt;
      sp.y += sp.vy * dt;
      sp.alpha -= dt * 1.1;
      if (sp.alpha <= 0) {
        this.sparks.splice(i, 1);
      }
    }
  }

  private render(timeSec: number): void {
    const ctx = this.ctx;
    const w = this.width;
    const h = this.height;
    const cx = w * 0.5 + this.pointerX * 6;
    const cy = h * 0.48 + this.pointerY * 4;
    const rx = Math.min(w * 0.42, 240);
    const ry = rx * 0.38;

    ctx.clearRect(0, 0, w, h);

    // Subtle crosshair axis lines
    ctx.strokeStyle = "rgba(255, 255, 255, 0.06)";
    ctx.lineWidth = 1;
    ctx.setLineDash([2, 4]);
    ctx.beginPath();
    ctx.moveTo(cx, 10);
    ctx.lineTo(cx, h - 10);
    ctx.moveTo(cx - rx * 1.14, cy);
    ctx.lineTo(cx + rx * 1.14, cy);
    ctx.stroke();

    // Rotating dashed orbital guide rings
    ctx.strokeStyle = "rgba(255, 255, 255, 0.05)";
    ctx.setLineDash([4, 8]);
    ctx.lineDashOffset = -this.orbitPhase * 14;
    ctx.beginPath();
    ctx.ellipse(cx, cy, rx * 1.06, ry * 1.06, -0.14 + this.tiltOffset, 0, Math.PI * 2);
    ctx.stroke();
    ctx.setLineDash([]);
    ctx.lineDashOffset = 0;

    // Stars
    ctx.font = '10px "JetBrains Mono", "Fira Code", monospace';
    ctx.textAlign = "center";
    ctx.textBaseline = "middle";
    for (const s of this.stars) {
      const twinkle = 0.15 + 0.45 * (0.5 + 0.5 * Math.sin(timeSec * s.speed + s.phase));
      ctx.fillStyle = `rgba(255, 255, 255, ${twinkle.toFixed(1)})`;
      ctx.fillText(s.char, s.x * w, s.y * h);
    }

    // Shooting comets
    for (const cm of this.comets) {
      const px = cm.x * w;
      const py = cm.y * h;
      ctx.strokeStyle = `rgba(255, 255, 255, ${(cm.alpha * 0.45).toFixed(2)})`;
      ctx.lineWidth = 1;
      ctx.beginPath();
      ctx.moveTo(px, py);
      ctx.lineTo(px - cm.vx * 42, py - cm.vy * 42);
      ctx.stroke();
      ctx.fillStyle = `rgba(255, 255, 255, ${cm.alpha.toFixed(2)})`;
      ctx.fillText("*", px, py);
    }

    // Shockwaves
    for (const sw of this.shockwaves) {
      ctx.strokeStyle = `rgba(255, 255, 255, ${(sw.alpha * 0.55).toFixed(2)})`;
      ctx.lineWidth = 1.2;
      ctx.beginPath();
      ctx.ellipse(cx, cy, rx * sw.radius, ry * sw.radius * 1.2, this.tiltOffset - 0.12, 0, Math.PI * 2);
      ctx.stroke();
    }

    // Back half of accretion disk
    this.renderDiskHalf(ctx, cx, cy, rx, ry, false);

    // Gravitational lensing photon arcs
    const horizonR = Math.max(22, rx * 0.19);
    ctx.strokeStyle = this.mode === "downloading" ? "rgba(255,255,255,0.28)" : "rgba(255,255,255,0.12)";
    ctx.lineWidth = 1;
    ctx.beginPath();
    ctx.arc(cx, cy, horizonR * 1.38, Math.PI * 1.12, Math.PI * 1.88);
    ctx.stroke();
    ctx.beginPath();
    ctx.arc(cx, cy, horizonR * 1.32, Math.PI * 0.12, Math.PI * 0.88);
    ctx.stroke();

    // Cached horizon glow
    const glowCanvas = this.getHorizonCache(horizonR);
    ctx.drawImage(glowCanvas, cx - glowCanvas.width / 2, cy - glowCanvas.height / 2);

    // Event horizon void
    ctx.fillStyle = "#040406";
    ctx.beginPath();
    ctx.ellipse(cx, cy, horizonR * 1.05, horizonR * 0.78, -0.08 + this.tiltOffset * 0.4, 0, Math.PI * 2);
    ctx.fill();

    ctx.strokeStyle = this.mode === "downloading" ? "rgba(255,255,255,0.65)" : "rgba(255,255,255,0.28)";
    ctx.lineWidth = 1.2;
    ctx.stroke();

    // Front half of accretion disk
    this.renderDiskHalf(ctx, cx, cy, rx, ry, true);

    // Relativistic jet sparks
    if (this.sparks.length > 0) {
      for (const sp of this.sparks) {
        ctx.fillStyle = `rgba(255, 255, 255, ${sp.alpha.toFixed(1)})`;
        ctx.fillText(sp.char, cx + sp.x * rx, cy + sp.y * rx);
      }
    }

    // Swallowed URL characters
    if (this.swallowed.length > 0) {
      ctx.font = 'bold 13px "JetBrains Mono", "Fira Code", monospace';
      for (const s of this.swallowed) {
        const x = cx + Math.cos(s.angle) * (rx * s.radius);
        const y = cy + Math.sin(s.angle) * (ry * s.radius * 1.25);
        ctx.fillStyle = `rgba(255, 255, 255, ${s.alpha.toFixed(2)})`;
        ctx.fillText(s.char, x, y);
      }
    }
  }

  private renderDiskHalf(
    ctx: CanvasRenderingContext2D,
    cx: number,
    cy: number,
    rx: number,
    ry: number,
    front: boolean
  ): void {
    const tilt = -0.14 + this.tiltOffset;
    const cosT = Math.cos(tilt);
    const sinT = Math.sin(tilt);
    const half = this.spriteSize / 2;
    const boost = this.mode === "downloading" ? 1 : 0;

    for (const p of this.particles) {
      const lx = Math.cos(p.angle) * (rx * p.radius);
      const ly = Math.sin(p.angle) * (ry * p.radius);
      const isFront = ly >= 0;
      if (isFront !== front) continue;

      const x = cx + lx * cosT - ly * sinT - half;
      const y = cy + lx * sinT + ly * cosT - half;
      const aIdx = Math.min(ALPHA_LEVELS.length - 1, p.alphaBucket + boost);
      const sprite = this.sprites[p.charIdx]?.[p.sizeBucket]?.[aIdx];
      if (sprite) {
        ctx.drawImage(sprite, x, y);
      }
    }
  }

  public destroy(): void {
    cancelAnimationFrame(this.rafId);
  }
}
