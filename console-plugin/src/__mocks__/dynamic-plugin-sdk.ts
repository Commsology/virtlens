// A stand-in for the console's SDK, which the console provides at run time. The
// plugin reads nothing from it but the two fetch functions, and tests set what they return.
export const consoleFetchJSON = jest.fn();
export const consoleFetch = jest.fn();
