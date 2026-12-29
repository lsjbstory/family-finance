import { createApp } from 'vue';
import 'line-awesome/dist/line-awesome/css/line-awesome.css';
import './family.scss';
import FamilyApp from './FamilyApp.vue';
import FamilyGuest from './FamilyGuest.vue';

// Use the visible area when a soft keyboard reduces the viewport without resizing the page.
const root = document.documentElement;
const viewport = window.visualViewport;
function updateViewport() {
    if (!viewport || viewport.scale !== 1) return;
    root.style.setProperty('--ff-height', viewport.height + 'px');
    root.style.setProperty('--ff-top', viewport.offsetTop + 'px');
}
updateViewport();
viewport?.addEventListener('resize', updateViewport);
viewport?.addEventListener('scroll', updateViewport);

if(location.pathname==='/aa'){
    document.title='AA 分账 · 共同记账';
    window.addEventListener('hashchange',()=>location.reload());
    createApp(FamilyGuest).mount('#app');
}else{

const gate=createApp(FamilyApp, {
    async onReady(mobile:boolean){
        root.classList.add(mobile ? 'ff-mobile' : 'ff-desktop');
        gate.unmount();
        history.replaceState(null,'','/');
        if(mobile){
            const sheet=document.createElement('link');
            sheet.rel='stylesheet';
            sheet.href=document.querySelector<HTMLMetaElement>('meta[name=mobile-css]')!.content;
            document.head.append(sheet);
            await import('./mobile-main');
        } else await import('./desktop-main');
    }
});
gate.mount('#app');

}
