import { useEffect, useRef, useState } from 'react';
import { applyTheme, loadChoice, resolveTheme, saveChoice, type CarbonTheme, type ThemeChoice } from './theme';

const DARK_QUERY = '(prefers-color-scheme: dark)';

export function useThemeChoice(): {
  choice: ThemeChoice;
  setChoice: (c: ThemeChoice) => void;
  theme: CarbonTheme;
} {
  const [choice, setChoiceState] = useState<ThemeChoice>(loadChoice);
  const choiceRef = useRef(choice);
  const [osDark, setOsDark] = useState(() => window.matchMedia(DARK_QUERY).matches);

  useEffect(() => {
    const mq = window.matchMedia(DARK_QUERY);
    const onChange = (e: MediaQueryListEvent) => {
      applyTheme(resolveTheme(choiceRef.current, e.matches));
      setOsDark(e.matches);
    };
    mq.addEventListener('change', onChange);
    return () => mq.removeEventListener('change', onChange);
  }, []);

  const theme = resolveTheme(choice, osDark);

  // Applied while rendering, not after: the charts below read the theme from the page as they render, and an
  // effect would run after them. Applying the same theme twice changes nothing.
  applyTheme(theme);

  const setChoice = (c: ThemeChoice) => {
    applyTheme(resolveTheme(c, osDark));
    choiceRef.current = c;
    saveChoice(c);
    setChoiceState(c);
  };
  return { choice, setChoice, theme };
}
