'use strict';
document.documentElement.classList.add('js');
const menu=document.querySelector('.menu');
const navigation=document.getElementById('navigation');
if(menu&&navigation){
  const close=()=>{menu.setAttribute('aria-expanded','false');navigation.classList.remove('open');};
  menu.addEventListener('click',()=>{const open=menu.getAttribute('aria-expanded')!=='true';menu.setAttribute('aria-expanded',String(open));navigation.classList.toggle('open',open);});
  navigation.querySelectorAll('a').forEach(a=>a.addEventListener('click',close));
  document.addEventListener('keydown',e=>{if(e.key==='Escape'){const wasOpen=menu.getAttribute('aria-expanded')==='true';close();if(wasOpen)menu.focus();}});
}
(async()=>{
  try{
    const response=await fetch('https://api.github.com/repos/Simonfas/virtualblend/releases/latest',{headers:{Accept:'application/vnd.github+json'}});
    if(!response.ok)return;
    const release=await response.json();
    if(release.draft||release.prerelease||!Array.isArray(release.assets))return;
    const asset=release.assets.find(a=>/^VirtualBlend(?:[-_.]v?[\d.]+)?\.exe$/i.test(a.name)&&typeof a.browser_download_url==='string'&&a.browser_download_url.startsWith('https://github.com/Simonfas/virtualblend/releases/download/'));
    if(!asset)return;
    document.querySelectorAll('[data-download]').forEach(a=>a.href=asset.browser_download_url);
    const version=asset.name.match(/v?\d+(?:\.\d+)+/i)?.[0]||release.tag_name;
    if(typeof version==='string')document.querySelectorAll('[data-version]').forEach(el=>el.textContent=/^\d/.test(version)?'v'+version:version);
    const note=document.querySelector('[data-release-note]');
    if(note&&asset.size>0){const danish=document.documentElement.lang==='da';note.textContent=(danish?'Seneste udgivelse · ':'Latest release · ')+new Intl.NumberFormat(danish?'da-DK':'en-US',{minimumFractionDigits:1,maximumFractionDigits:1}).format(asset.size/1048576)+' MB';}
  }catch{/* The verified static download remains usable if GitHub is unavailable. */}
})();

// Preserve the current section when switching language.
document.querySelectorAll('.language-switch a').forEach(link=>{link.addEventListener('click',()=>{const hash=window.location.hash;if(hash&&document.getElementById(hash.slice(1)))link.hash=hash;});});
