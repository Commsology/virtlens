import path from 'node:path';

// The copied sibling source imports "@/..." for its own src folder.
export default { resolve: { alias: { '@': path.resolve(import.meta.dirname, 'src') } } };
