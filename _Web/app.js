(function () {
  'use strict';
  const K = window.KATALOG || { titel: 'LANPARTY', spiele: [], utilities: [] };
  const VORAB = !!window.VORAB;
  const LOKAL = location.protocol === 'file:';
  const $ = (s, w) => (w || document).querySelector(s);
  const inhalt = $('#inhalt');
  let stand = null; // Likes und Stimmen, nur mit Server
  const filter = { text: '', anzahl: '', genre: '', modus: '', groesse: '', bezug: '', ohne: false, sort: 'name' };

  const esc = s => String(s == null ? '' : s).replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
  const code = s => esc(s).replace(/`([^`]+)`/g, '<code>$1</code>');
  const web = u => /^https?:\/\//i.test(u || '') ? esc(u) : '';
  const groesse = b => !b ? '' : b >= 2 ** 30 ? (b / 2 ** 30).toFixed(1).replace('.', ',') + ' GB' : b >= 2 ** 20 ? Math.round(b / 2 ** 20) + ' MB' : Math.max(1, Math.round(b / 1024)) + ' KB';
  const spieler = s => !s.spieler ? '' : s.spieler.min === s.spieler.max ? s.spieler.max + ' Spieler' : s.spieler.min + ' bis ' + s.spieler.max + ' Spieler';
  const INSTALL = { keine: 'Nur entpacken', setup: 'Muss installiert werden', steam: 'Über Steam' };
  const STATUS = { getestet: 'Im LAN getestet', server: 'Startet, LAN-Server antwortet. Mit mehreren PCs noch nicht getestet', startet: 'Startet, im LAN noch nicht getestet', ungetestet: 'Noch nicht getestet' };
  const HERZ = '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 20.5S3.5 15.4 3.5 9.2A4.7 4.7 0 0 1 12 6.4a4.7 4.7 0 0 1 8.5 2.8c0 6.2-8.5 11.3-8.5 11.3z"/></svg>';

  const FARBEN = ['#8c3b2e', '#2d5f73', '#6b5a1e', '#4d6b3c', '#70405f', '#3f5188', '#8a4a17', '#2f6a5c'];
  function farbe(name) { let h = 0; for (const c of name) h = (h * 31 + c.charCodeAt(0)) >>> 0; return FARBEN[h % FARBEN.length]; }
  function cover(e) {
    return e.cover ? `<div class="cover"><img class="hinten" src="${esc(e.cover)}" alt="" loading="lazy"><img src="${esc(e.cover)}" alt="" loading="lazy"></div>`
      : `<div class="cover leer" style="--c:${farbe(e.name)}" aria-hidden="true"><span>${esc(e.name)}</span></div>`;
  }
  const schritte = l => '<ol>' + l.map(s => `<li>${code(s)}</li>`).join('') + '</ol>';
  const abschnitt = (titel, l) => l && l.length ? `<section><h2>${titel}</h2>${schritte(l)}</section>` : '';

  function knoepfe(e) {
    if (!stand) return '';
    return `<button class="knopf" data-like="${esc(e.id)}">${HERZ}<span class="zahl"></span></button>
      <button class="knopf" data-stimme="${esc(e.id)}"></button>`;
  }
  function zahlen() {
    if (!stand) return;
    document.querySelectorAll('[data-like]').forEach(b => {
      const id = b.dataset.like, n = stand.likes[id] || 0;
      b.setAttribute('aria-pressed', stand.meineLikes.includes(id));
      b.setAttribute('aria-label', `Gefällt mir, bisher ${n}`);
      $('.zahl', b).textContent = n;
    });
    document.querySelectorAll('[data-stimme]').forEach(b => {
      const mein = stand.meineStimmen.includes(b.dataset.stimme);
      b.setAttribute('aria-pressed', mein);
      b.textContent = mein ? 'Gestimmt' : 'Dafür stimmen';
    });
  }

  // ---------- Übersicht ----------
  function passt(e) {
    const f = filter;
    const heu = [e.name, e.kurz, e.beschreibung, e.plattform].concat(e.genre || [], e.modus || []).join(' ').toLowerCase();
    if (!f.text.toLowerCase().split(/\s+/).every(w => heu.includes(w))) return false;
    if (+f.anzahl > 0 && !(e.spieler && e.spieler.max >= +f.anzahl)) return false;
    if (f.genre && !(e.genre || []).includes(f.genre)) return false;
    if (f.modus && !(e.modus || []).includes(f.modus)) return false;
    if (f.groesse && !(e.bytes && e.bytes <= +f.groesse * 2 ** 30)) return false;
    if (f.bezug && e.bezug !== f.bezug) return false;
    return !(f.ohne && e.installation !== 'keine');
  }
  function sortiert(l) {
    const n = (a, b) => a.name.localeCompare(b.name, 'de');
    const nach = {
      name: n,
      likes: (a, b) => (stand ? (stand.likes[b.id] || 0) - (stand.likes[a.id] || 0) : 0) || n(a, b),
      groesse: (a, b) => (a.bytes || Infinity) - (b.bytes || Infinity) || n(a, b),
      spieler: (a, b) => (b.spieler ? b.spieler.max : 0) - (a.spieler ? a.spieler.max : 0) || n(a, b)
    };
    return l.slice().sort((a, b) => nach[filter.sort](a, b) || 0);
  }
  const werte = feld => [...new Set(K.spiele.flatMap(s => s[feld] || []))].sort((a, b) => a.localeCompare(b, 'de'));
  function auswahl(name, titel, opt) {
    return `<label>${titel}<select name="${name}">` + opt.map(([w, t]) => `<option value="${esc(w)}"${String(filter[name]) === w ? ' selected' : ''}>${esc(t)}</option>`).join('') + '</select></label>';
  }
  function seiteSpiele() {
    const alle = [['', 'Alle']];
    inhalt.innerHTML = `<form class="filter" role="search">
      <label class="suche">Suche<input type="search" name="text" value="${esc(filter.text)}" placeholder="Name, Genre oder Stichwort"></label>
      <label>Wir sind<input type="number" name="anzahl" min="1" max="99" value="${esc(filter.anzahl)}" placeholder="Anzahl Leute"></label>
      ${auswahl('genre', 'Genre', alle.concat(werte('genre').map(x => [x, x])))}
      ${auswahl('modus', 'Spielart', alle.concat(werte('modus').map(x => [x, x])))}
      ${auswahl('groesse', 'Größe', [['', 'Egal'], ['0.5', 'Bis 500 MB'], ['2', 'Bis 2 GB'], ['5', 'Bis 5 GB'], ['10', 'Bis 10 GB']])}
      ${auswahl('bezug', 'Kosten', [['', 'Egal'], ['gratis', 'Gratis'], ['kauf', 'Muss man besitzen']])}
      ${auswahl('sort', 'Sortieren', [['name', 'Name'], ...(stand ? [['likes', 'Beliebteste zuerst']] : []), ['spieler', 'Meiste Spieler zuerst'], ['groesse', 'Kleinste zuerst']])}
      <label class="haken"><input type="checkbox" name="ohne"${filter.ohne ? ' checked' : ''}>Ohne Installation</label>
    </form><div class="treffer"><span id="anzahl" aria-live="polite"></span><button class="knopf" id="reset" type="button">Filter zurücksetzen</button></div><div class="kacheln"></div>`;
    const form = $('.filter');
    form.addEventListener('submit', e => e.preventDefault());
    form.addEventListener('input', e => {
      const t = e.target;
      filter[t.name] = t.type === 'checkbox' ? t.checked : t.value;
      liste();
    });
    $('#reset').addEventListener('click', () => {
      Object.assign(filter, { text: '', anzahl: '', genre: '', modus: '', groesse: '', bezug: '', ohne: false });
      seiteSpiele();
      $('[name=text]').focus();
    });
    liste();
  }
  function liste() {
    const l = sortiert(K.spiele.filter(passt));
    const aktiv = filter.text || filter.anzahl || filter.genre || filter.modus || filter.groesse || filter.bezug || filter.ohne;
    $('#anzahl').textContent = aktiv ? `${l.length} von ${K.spiele.length} Spielen` : `${l.length} Spiele`;
    $('#reset').hidden = !aktiv;
    $('.kacheln').innerHTML = l.map(e => {
      const f = [spieler(e), groesse(e.bytes), e.bezug === 'gratis' ? '<span class="gratis">Gratis</span>' : e.bezug === 'unklar' ? '' : esc(e.plattform || 'Kaufspiel')].filter(Boolean).join(', ');
      return `<article class="kachel"><a href="#/spiel/${encodeURIComponent(e.id)}">${cover(e)}<div class="text"><h2>${esc(e.name)}</h2><p>${esc(e.kurz)}</p><div class="fakten">${f}</div></div></a>${stand ? `<div class="aktionen">${knoepfe(e)}</div>` : ''}</article>`;
    }).join('') || `<p class="leer-hinweis">${K.spiele.length ? 'Kein Spiel passt zu diesen Filtern.' : 'Noch keine Spiele eingetragen.'}</p>`;
    zahlen();
  }

  // ---------- Downloads ----------
  function datei(d, haupt) {
    const info = [d.version ? 'Version ' + d.version : '', groesse(d.bytes), d.hinweis].filter(Boolean).map(esc).join(', ');
    const link = d.pfad && (!VORAB || d.online) ? `<a class="knopf${haupt ? ' haupt' : ''}" href="${esc(d.pfad)}" download>Herunterladen</a>`
      : web(d.url) ? `<a class="knopf" href="${web(d.url)}" target="_blank" rel="noopener">Von der Originalseite laden</a>`
      : VORAB ? '<small>Gibt es auf der Party vom Server.</small>'
      : '<small class="fehlt">Diese Datei fehlt noch auf dem Server.</small>';
    return `<div class="datei"><div class="name">${esc(d.titel)}</div>${info ? `<small>${info}</small>` : ''}${link}</div>`;
  }

  // Kaufspiele: nur am LAN-Server und erst nach Bestätigung
  function besitz(e) {
    const l = e.fuer_besitzer || [];
    if (!l.length) return '';
    if (VORAB || !stand) return '<p>Wer es besitzt, bekommt die Installationsdateien auf der Party vom LAN-Server.</p>';
    if (!stand.besitz.includes(e.id)) {
      return `<p>Ich habe ${esc(e.name)} selbst gekauft und nutze meinen eigenen Key oder Account.</p><button class="knopf haupt" data-besitz="${esc(e.id)}">Ja, bestätigen</button>`;
    }
    return l.map((d, i) => datei(d, i === 0)).join('') + `<button class="knopf" data-besitz="${esc(e.id)}">Bestätigung zurücknehmen</button>`;
  }

  // ---------- Spielseite ----------
  function seiteSpiel(id) {
    const e = K.spiele.find(s => s.id === id);
    if (!e) { inhalt.innerHTML = '<h1>Dieses Spiel gibt es hier nicht</h1><p><a href="#/">Zur Übersicht</a></p>'; return; }
    document.title = e.name + ' – ' + K.titel;
    const fakten = [['Spieler', spieler(e)], ['Eine Runde', e.runde], ['Spielart', (e.modus || []).join(', ')], ['Genre', (e.genre || []).join(', ')], ['Jahr', e.jahr], ['Größe', groesse(e.bytes)],
      ['Installation', INSTALL[e.installation] || e.installation], ['Kosten', e.bezug === 'gratis' ? 'Gratis' : e.bezug === 'unklar' ? 'Noch nicht geklärt' : 'Eigene Kopie nötig' + (e.plattform ? ' (' + e.plattform + ')' : '')], ['Stand', STATUS[e.status] || e.status]]
      .filter(x => x[1]).map(([a, b]) => `<dt>${a}</dt><dd>${esc(b)}</dd>`).join('');
    const braucht = (e.braucht || []).map(b => K.utilities.find(u => u.id === b)).filter(Boolean);
    const kauf = e.bezug === 'kauf' ? `<p>Dieses Spiel muss jeder selbst gekauft haben.</p><div id="besitz">${besitz(e)}</div>${(e.shop || []).filter(l => web(l.url)).map(l => `<a class="knopf" href="${web(l.url)}" target="_blank" rel="noopener">${esc(l.titel)}</a>`).join(' ')}` : '';
    const dl = (e.downloads || []).map((d, i) => datei(d, i === 0)).join('');
    const text = (e.beschreibung || '').split(/\n\s*\n/).filter(Boolean).map(p => `<p>${esc(p)}</p>`).join('');
    inhalt.innerHTML = `<a class="zurueck" href="#/">Alle Spiele</a>
      <div class="detailkopf">${cover(e)}<div><h1>${esc(e.name)}</h1><p class="kurz">${esc(e.kurz)}</p><div class="aktionen">${knoepfe(e)}</div></div></div>
      <div class="spalten"><div>
        ${text ? `<section><h2>Worum geht's?</h2>${text}</section>` : ''}
        ${e.bilder && e.bilder.length ? `<section><h2>Bilder</h2><div class="bilder">${e.bilder.map((b, i) => `<a href="${esc(b)}" target="_blank"><img src="${esc(b)}" alt="Bild ${i + 1} aus ${esc(e.name)}" loading="lazy"></a>`).join('')}</div></section>` : ''}
        ${e.cover && e.bildnachweis ? `<p class="nachweis">Bildnachweis: ${e.bildnachweis.map(esc).join('; ')}</p>` : ''}
        ${e.zuhause && e.zuhause.length ? `<section class="zuhause"><h2>Vor der Party zu Hause</h2>${schritte(e.zuhause)}</section>` : ''}
        ${abschnitt('Einrichten', e.einrichtung)}
        ${e.key ? `<section><h2>Dein Key</h2>${keyText(e.key)}<p><a href="#/keys">Mehr Wege, alte Keys zu finden</a></p></section>` : ''}
        ${e.patches && e.patches.length ? `<section><h2>Patches</h2>${e.patches.length > 1 ? '<p>In dieser Reihenfolge installieren.</p>' : ''}${e.patches.map(p => datei(p) + (p.schritte ? schritte(p.schritte) : '')).join('')}</section>` : ''}
        ${abschnitt('LAN-Partie erstellen', e.hosten)}${abschnitt('Einer Partie beitreten', e.beitreten)}
        ${e.probleme && e.probleme.length ? `<section><h2>Wenn etwas klemmt</h2>${e.probleme.map(p => `<h3>${esc(p.problem)}</h3><p>${code(p.loesung)}</p>`).join('')}</section>` : ''}
      </div><aside>
        <section><h2>Download</h2>${kauf}${dl || (kauf ? '' : '<p>Für dieses Spiel ist noch kein Download eingetragen.</p>')}</section>
        <section><h2>Auf einen Blick</h2><dl>${fakten}</dl></section>
        ${braucht.length ? `<section><h2>Braucht außerdem</h2><ul class="schlicht">${braucht.map(u => `<li><a href="#/utilities/${encodeURIComponent(u.id)}">${esc(u.name)}</a></li>`).join('')}</ul></section>` : ''}
        ${e.ports ? `<section><h2>Ports</h2><p>${esc(e.ports)}</p></section>` : ''}
        ${e.links && e.links.length ? `<section><h2>Links</h2><ul class="schlicht">${e.links.filter(l => web(l.url)).map(l => `<li><a href="${web(l.url)}" target="_blank" rel="noopener">${esc(l.titel)}</a></li>`).join('')}</ul></section>` : ''}
      </aside></div>`;
    zahlen();
  }

  // ---------- Utilities ----------
  function seiteUtilities(id) {
    inhalt.innerHTML = `<h1>Utilities</h1><p class="einleitung">Zusätze, die ältere Spiele brauchen. Nur installieren, wenn ein Spiel danach fragt oder nicht startet.</p>` +
      (K.utilities.map(u => `<section class="utility" id="u-${esc(u.id)}"><div><h2>${esc(u.name)}</h2><p>${esc(u.kurz)}</p>
        <details${u.id === id ? ' open' : ''}><summary>Anleitung</summary>${u.zuhause ? `<h3>Mit Internet, zu Hause</h3>${schritte(u.zuhause)}<h3>Auf der Party</h3>` : ''}${schritte(u.einrichtung || [])}${(u.probleme || []).map(p => `<h3>${esc(p.problem)}</h3><p>${code(p.loesung)}</p>`).join('')}</details></div>
        <div>${(u.downloads || []).map(d => datei(d)).join('')}</div></section>`).join('') || '<p class="leer-hinweis">Noch keine Utilities eingetragen.</p>');
    const ziel = id && document.getElementById('u-' + id);
    if (ziel) ziel.scrollIntoView();
  }

  // ---------- Keys ----------
  const keyText = k => (k.finden ? `<h3>Alten Key finden</h3>${schritte(k.finden)}` : '') + (k.eingeben ? `<h3>Key eintragen</h3>${schritte(k.eingeben)}` : '');
  function seiteKeys() {
    const u = K.utilities.find(x => x.id === 'Eigene Keys anzeigen');
    const mit = K.spiele.filter(s => s.key), ohne = K.spiele.filter(s => s.bezug === 'kauf' && !s.key);
    inhalt.innerHTML = `<h1>Keys finden und eintragen</h1><p class="einleitung">Am besten zu Hause erledigen. Such deine Keys, bevor du ein altes Spiel deinstallierst oder den PC neu aufsetzt.</p>
      <div class="spalten"><div>
      <section><h2>Hier liegen deine alten Keys</h2>${schritte([
        'Verpackung: auf der Rückseite des Handbuchs, in der Hülle oder auf einem Aufkleber an der CD.',
        'Steam: Bibliothek öffnen, Rechtsklick auf das Spiel, Verwalten, dann CD-Keys. Den Punkt gibt es nur bei Spielen mit Key.',
        'E-Mails: nach dem Spielnamen und „CD-Key“, „Seriennummer“ oder „Bestellung“ suchen.',
        'Kundenkonto: bei Blizzard, EA oder Ubisoft anmelden und die registrierten Spiele ansehen.',
        'Alter PC: Ist das Spiel dort noch installiert, zeigt das Skript auf dieser Seite viele Keys an.'])}</section>
      <section><h2>Damit es auf der Party klappt</h2>${schritte([
        'Jeder nimmt seinen eigenen Key. Haben zwei denselben, wirft der Server oft einen davon raus.',
        'Key abfotografieren oder aufschreiben und mitbringen. Auf der Party gibt es kein Internet zum Nachsehen.',
        'Beim Eintippen auf 0 und O, 1 und I sowie 8 und B achten.',
        'Key nicht herumzeigen und nicht in den Chat schreiben.'])}</section>
      ${mit.map(s => `<section><h2><a href="#/spiel/${encodeURIComponent(s.id)}">${esc(s.name)}</a></h2>${keyText(s.key)}</section>`).join('')}
      </div><aside>${u ? `<section><h2>${esc(u.name)}</h2><p>${esc(u.kurz)}</p>${(u.downloads || []).map(d => datei(d, true)).join('')}${schritte(u.einrichtung || [])}</section>` : ''}
      ${ohne.length ? `<section><h2>Hier brauchst du keinen Key</h2><ul class="schlicht">${ohne.map(s => `<li><a href="#/spiel/${encodeURIComponent(s.id)}">${esc(s.name)}</a>${/^Steam$/.test(s.plattform) ? ', läuft über deinen Steam-Account' : ''}</li>`).join('')}</ul></section>` : ''}</aside></div>`;
  }

  // ---------- Abstimmung ----------
  const name = id => { const e = K.spiele.find(s => s.id === id); return e ? e.name : id; };
  function seiteAbstimmung() {
    if (!stand) { inhalt.innerHTML = '<h1>Abstimmung</h1><p class="leer-hinweis">Die Abstimmung gibt es nur auf dem LANPARTY-Server, nicht auf dem Stick.</p>'; return; }
    const frei = stand.proPerson - stand.meineStimmen.length;
    const l = K.spiele.filter(s => stand.stimmen[s.id]).sort((a, b) => stand.stimmen[b.id] - stand.stimmen[a.id] || a.name.localeCompare(b.name, 'de'));
    const max = l.length ? stand.stimmen[l[0].id] : 1;
    const letzte = stand.verlauf[stand.verlauf.length - 1];
    inhalt.innerHTML = `${letzte ? `<div class="gewinner">Als Nächstes spielen wir<strong>${esc(name(letzte.spiel))}</strong>${letzte.stimmen} ${letzte.stimmen === 1 ? 'Stimme' : 'Stimmen'}${letzte.gelost ? ', bei Gleichstand ausgelost' : ''}, entschieden um ${esc(letzte.zeit)} Uhr</div>` : ''}
      <h1>Was spielen wir ${letzte ? 'danach' : 'als Nächstes'}?</h1>
      <p class="einleitung">Du hast noch ${frei} von ${stand.proPerson} Stimmen. ${stand.waehler} ${stand.waehler === 1 ? 'Person hat' : 'Leute haben'} schon abgestimmt.</p>
      ${l.length ? `<ol class="rang">${l.map(s => `<li><div><a href="#/spiel/${encodeURIComponent(s.id)}">${esc(s.name)}</a><div class="balken"><i style="width:${stand.stimmen[s.id] / max * 100}%"></i></div></div><div class="aktionen"><span class="knopf" style="border-color:transparent;background:none;cursor:default"><span class="zahl">${stand.stimmen[s.id]}</span></span><button class="knopf" data-stimme="${esc(s.id)}"></button></div></li>`).join('')}</ol>` : '<p class="leer-hinweis">Noch keine Stimmen. Such dir in der Übersicht ein Spiel aus.</p>'}
      <div class="aktionen"><a class="knopf" href="#/">Spiele ansehen</a>${(stand.admin || stand.pin) && l.length ? '<button class="knopf haupt" id="runde">Runde beenden</button>' : ''}</div>
      ${stand.verlauf.length > 1 ? `<section style="margin-top:2.5rem"><h2>Bisherige Runden</h2><ul class="schlicht">${stand.verlauf.slice(0, -1).reverse().map(r => `<li>${esc(r.zeit)} Uhr: ${esc(name(r.spiel))}</li>`).join('')}</ul></section>` : ''}`;
    zahlen();
  }

  // ---------- Server ----------
  let meldungT;
  function melde(t) { $('#meldung').textContent = t; clearTimeout(meldungT); meldungT = setTimeout(() => { $('#meldung').textContent = ''; }, 5000); }
  async function sende(was, daten) {
    try {
      const r = await fetch('/api/' + was, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(daten) });
      if (!r.ok) { melde((await r.text()).trim()); return; }
      uebernehme(await r.json());
    } catch (e) { melde('Der Server antwortet nicht. Bist du noch im LAN?'); }
  }
  function uebernehme(neu) {
    const erstes = !stand, anders = JSON.stringify(neu) !== JSON.stringify(stand);
    const besitzNeu = stand && JSON.stringify(neu.besitz) !== JSON.stringify(stand.besitz);
    stand = neu;
    if (erstes) { $('[data-tab=abstimmung]').hidden = false; zeige(true); return; }
    if (!anders) return;
    if (location.hash.startsWith('#/abstimmung')) {
      const a = document.activeElement, f = a && a.dataset && a.dataset.stimme;
      seiteAbstimmung();
      if (f) { const b = [...document.querySelectorAll('[data-stimme]')].find(x => x.dataset.stimme === f); if (b) b.focus(); }
    } else {
      const b = $('#besitz'), e = b && K.spiele.find(s => location.hash === '#/spiel/' + encodeURIComponent(s.id));
      if (besitzNeu && e) { b.innerHTML = besitz(e); const x = $('a,button', b); if (x) x.focus(); }
      zahlen();
    }
  }
  async function hole() {
    if (document.hidden) return;
    try { const r = await fetch('/api/stand'); if (r.ok) uebernehme(await r.json()); } catch (e) { /* nächster Versuch kommt */ }
  }
  document.addEventListener('click', e => {
    const b = e.target.closest('button');
    if (!b || !stand) return;
    if (b.dataset.like) sende('like', { id: b.dataset.like, an: !stand.meineLikes.includes(b.dataset.like) });
    else if (b.dataset.stimme) sende('stimme', { id: b.dataset.stimme, an: !stand.meineStimmen.includes(b.dataset.stimme) });
    else if (b.dataset.besitz) sende('besitz', { id: b.dataset.besitz, an: !stand.besitz.includes(b.dataset.besitz) });
    else if (b.id === 'runde') {
      if (stand.admin) { if (confirm('Runde beenden? Der Gewinner steht dann fest und alle Stimmen werden zurückgesetzt.')) sende('runde', {}); }
      else { const pin = prompt('Admin-PIN, um die Runde zu beenden:'); if (pin) sende('runde', { pin }); }
    }
  });

  // ---------- Navigation ----------
  let scrollListe = 0, vorher = '';
  function zeige(bleib) {
    const t = location.hash.replace(/^#\/?/, '').split('/');
    let id = '';
    try { id = decodeURIComponent(t[1] || ''); } catch (e) { /* kaputter Link */ }
    if (vorher === '' && !bleib) scrollListe = window.scrollY;
    document.title = K.titel;
    const tab = t[0] === 'keys' || t[0] === 'utilities' || t[0] === 'abstimmung' ? t[0] : 'spiele';
    document.querySelectorAll('[data-tab]').forEach(a => a.dataset.tab === tab ? a.setAttribute('aria-current', 'page') : a.removeAttribute('aria-current'));
    if (t[0] === 'spiel') seiteSpiel(id); else if (t[0] === 'utilities') seiteUtilities(id); else if (t[0] === 'keys') seiteKeys(); else if (t[0] === 'abstimmung') seiteAbstimmung(); else seiteSpiele();
    if (!bleib) {
      if (!(t[0] === 'utilities' && id)) window.scrollTo(0, t[0] ? 0 : scrollListe);
      inhalt.focus({ preventScroll: true });
    }
    vorher = t[0];
  }
  $('.marke').textContent = K.titel;
  window.addEventListener('hashchange', () => zeige());
  zeige(true);
  if (!LOKAL && !VORAB) { hole(); setInterval(hole, 4000); }
})();
