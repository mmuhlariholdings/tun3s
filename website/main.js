// Draws the illustrative heatmap in the hero and cycles the command prompt.
// No network, no storage, no tracking.
(function () {
  'use strict';

  var grid = document.getElementById('grid');
  if (grid) {
    var loads = [20, 40, 60, 80, 100, 120, 140, 160];
    var rpms = [1000, 1500, 2000, 2500, 3000, 3500, 4000, 4500];
    // Thermal palette (ADR-0009): blue → cyan → green → yellow → red.
    var stops = [[38, 70, 200], [20, 160, 200], [40, 175, 90], [235, 205, 40], [220, 50, 40]];

    function colour(t) {
      t = Math.max(0, Math.min(1, t)) * (stops.length - 1);
      var i = Math.min(Math.floor(t), stops.length - 2), f = t - i;
      var a = stops[i], b = stops[i + 1];
      return [0, 1, 2].map(function (k) { return Math.round(a[k] + (b[k] - a[k]) * f); });
    }

    function value(r, c) {
      var rpm = rpms[r], load = loads[c];
      var spool = Math.min(1, Math.max(0, (rpm - 600) / 2600));
      var taper = rpm > 3800 ? 1 - (rpm - 3800) / 3500 : 1;
      return Math.round(1013 + 1350 * Math.pow(load / 160, 1.25) * spool * taper);
    }

    var vals = [], min = Infinity, max = -Infinity;
    rpms.forEach(function (_, r) {
      vals[r] = loads.map(function (_, c) {
        var v = value(r, c);
        min = Math.min(min, v); max = Math.max(max, v);
        return v;
      });
    });

    // Cells a 3rd-gear pull would pass through, with sample counts.
    var hits = { '2,3': 4, '3,4': 9, '3,5': 6, '4,5': 12, '4,6': 7, '5,6': 10, '5,7': 5, '6,7': 8 };
    var cursor = '4,5';

    var frag = document.createDocumentFragment();
    function cell(text, cls) {
      var s = document.createElement('span');
      s.className = cls; s.textContent = text; frag.appendChild(s); return s;
    }

    cell('rpm\\load', 'ax corner');
    loads.forEach(function (l) { cell(String(l), 'ax'); });
    rpms.forEach(function (rpm, r) {
      cell(String(rpm), 'ax ax-y');
      loads.forEach(function (_, c) {
        var v = vals[r][c], rgb = colour((v - min) / (max - min));
        var lum = 0.2126 * rgb[0] + 0.7152 * rgb[1] + 0.0722 * rgb[2];
        var key = r + ',' + c, cls = 'c';
        if (hits[key]) cls += hits[key] >= 8 ? ' hit hit-hi' : ' hit';
        if (key === cursor) cls += ' cur';
        var s = cell(String(v), cls);
        s.style.background = 'rgb(' + rgb.join(',') + ')';
        s.style.color = lum > 140 ? '#111' : '#fff';
      });
    });
    grid.appendChild(frag);
  }

  var reduce = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;

  var prompt = document.getElementById('prompt');
  if (prompt && !reduce) {
    var cmds = [':tables', '/c:boost m:', ':logs', ':diff', '/h: target', ':rev'];
    var ci = 0, pos = cmds[0].length, deleting = true;
    setInterval(function () {
      if (deleting) {
        pos--;
        if (pos <= 0) { deleting = false; ci = (ci + 1) % cmds.length; }
      } else {
        pos++;
        if (pos >= cmds[ci].length) { deleting = true; pos = cmds[ci].length + 18; }
      }
      var cmd = cmds[ci];
      prompt.textContent = cmd.slice(0, Math.max(0, Math.min(pos, cmd.length)));
    }, 90);
  }

  // Boost gauge: -1..2 bar over 270 degrees, starting at 135 degrees.
  // Idles at vacuum, and builds boost as you scroll through the hero.
  var needle = document.getElementById('needle');
  function needleAt(bar) {
    if (needle) needle.style.transform = 'rotate(' + (135 + ((bar + 1) / 3) * 270) + 'deg)';
  }

  // Parallax: elements with data-speed drift relative to the viewport centre.
  var layers = [].slice.call(document.querySelectorAll('[data-speed]'));
  var ticking = false;
  function frame() {
    ticking = false;
    var vh = window.innerHeight, y = window.scrollY;
    layers.forEach(function (el) {
      var r = el.parentElement.getBoundingClientRect();
      if (r.bottom < -200 || r.top > vh + 200) return;
      var offset = (r.top + r.height / 2 - vh / 2) * parseFloat(el.dataset.speed);
      el.style.transform = 'translate3d(0,' + offset.toFixed(1) + 'px,0)';
    });
    needleAt(-0.6 + Math.min(1, y / (vh * 0.8)) * 2.2);
  }
  function onScroll() {
    if (!ticking) { ticking = true; requestAnimationFrame(frame); }
  }

  if (reduce) {
    needleAt(0.8);
  } else {
    window.addEventListener('scroll', onScroll, { passive: true });
    window.addEventListener('resize', onScroll);
    // Sweep the needle once on load, like a gauge self-test.
    setTimeout(function () { needleAt(2); }, 250);
    setTimeout(frame, 1250);

    // Reveal content as it scrolls into view.
    if ('IntersectionObserver' in window) {
      var io = new IntersectionObserver(function (entries) {
        entries.forEach(function (e) {
          if (e.isIntersecting) { e.target.classList.add('in'); io.unobserve(e.target); }
        });
      }, { rootMargin: '0px 0px -8% 0px' });
      document.querySelectorAll('.section h2, .section-lede, .features li, .node, .session, .checks, .isnt, .inst, .faq, .rules, .commit, .milestones, .mega').forEach(function (el) {
        el.classList.add('reveal');
        io.observe(el);
      });
    }
  }
})();
