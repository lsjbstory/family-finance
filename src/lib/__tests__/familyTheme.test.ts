import { describe,expect,it } from 'vitest';
import {overviewTint,presets} from '../familyTheme';
describe('mobile family cards',()=>{
 for(const dark of [true,false]) it('follows theme including saved defaults, dark='+dark,()=>{
    const stock=dark?'7f5e4b':'edddcd';
    const colors=presets.map(c=>overviewTint(stock,stock,dark,c));
    expect(new Set(colors).size).toBe(presets.length);
    expect(overviewTint(undefined,stock,dark,presets[1])).toBe(colors[1]);
    expect(overviewTint('113355',stock,dark,presets[1])).toBe('113355');
    expect(overviewTint(stock,stock,dark)).toBe(stock);
 });
});
