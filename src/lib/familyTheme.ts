import { computed, ref } from 'vue';

export const presets = ['#c67e48','#3376cf','#078474','#894eb6','#cb4766','#435170'] as const;
const key = 'family.theme';
const saved = typeof window === 'undefined' ? '' : localStorage.getItem(key) || '';
export const seed = ref(/^#[0-9a-f]{6}$/i.test(saved) ? saved : presets[0]);


export function palette(hex:string, dark=false) {
    const [r=0,g=0,b=0] = [1,3,5].map(i=>parseInt(hex.slice(i,i+2),16)/255);
    const max = Math.max(r,g,b);
    const d = max - Math.min(r,g,b);
    const h = !d ? 210 : 60*(max===r?(g-b)/d:max===g?(b-r)/d+2:(r-g)/d+4);
    const hue = (offset:number,s:number,l:number)=>`hsl(${Math.round(h+offset+360)%360},${s}%,${l}%)`;
    const chroma = Math.round(Math.min(72,10+d*100));
    const linear = (v:number)=>v<=0.04045?v/12.92:((v+0.055)/1.055)**2.4;
    const brightness = 0.2126*linear(r)+0.7152*linear(g)+0.0722*linear(b);
    const neutral = d ? 14 : 4;
    const ink = (offset:number)=>hue(offset,chroma,dark?76:Math.round(20+max*6));
    return {
        css:{
            '--seed':hex, '--on-seed':brightness>0.179?'#000':'#fff', '--brand':ink(0), '--accent':hue(0,chroma,44),
            '--surface':dark?hue(0,neutral,13):'white', '--soft':hue(0,chroma,dark?21:95), '--subtle':hue(0,neutral,dark?7:97),
            '--border':hue(0,neutral,dark?32:88), '--text':hue(0,neutral,dark?93:18),
            '--muted':hue(0,neutral,dark?74:35), '--income':ink(150), '--expense':ink(-35),
            '--danger':dark?'#ff879a':'#aa243f'
        },
        charts:[0,180,-32,145,60,215,275,110,30,245].map((angle,i)=>hue(angle,Math.max(chroma,46),[46,38,52,45,47][i%5]!))
    };
}
export const theme = computed(()=>palette(seed.value));

// Older layouts persist the two stock colors. Other explicit colors are user choices.
export function overviewTint(value:string|undefined, preset:string, dark:boolean, primary?:string):string {
    if (!primary || !/^#[0-9a-f]{6}$/i.test(primary) || (value && value.toLowerCase() !== preset)) return value ?? preset;
    const base=dark? 18:255, weight=dark?0.46:0.24;
    return [1,3,5].map(i=>Math.round(base*(1-weight)+parseInt(primary.slice(i,i+2),16)*weight).toString(16).padStart(2,'0')).join('');
}
