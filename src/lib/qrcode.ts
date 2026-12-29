import services from './services.ts';
import { embedded } from './familySettingsSession.ts';

export function getMobileUrlQrCodePath(): string {
    return services.generateQrCodeUrl(embedded?.workspace ? 'family_url' : 'mobile_url');
}
