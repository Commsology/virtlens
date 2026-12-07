const EventEmitter = require('events');

// Finds the messages written as %plugin__virtlens~Text% in console-extensions.json.
module.exports.ExtensionsLexer = class extends EventEmitter {
  extract(content) {
    const keys = [];
    JSON.parse(content, (_key, value) => {
      const match = typeof value === 'string' && value.match(/^%(.+)%$/);
      if (match) keys.push({ key: match[1] });
      return value;
    });
    return keys;
  }
};
