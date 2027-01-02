import { useEffect } from 'react';
import { useQuery } from '@tanstack/react-query';
import { request } from './api';

/** Which ways in this deployment offers, and what it is: /auth/sso/config. */
export type Methods = {
  enabled?: boolean;
  provider_name?: string;
  /** The picture the button shows in place of the name. */
  provider_logo?: string;
  start_url?: string;
  local_login?: boolean;
  eid_login?: boolean;
  username_login?: boolean;
  passkey_login?: boolean;
  dev_login?: boolean;
  /** What this platform is called. */
  name?: string;
  places?: string[];
  /** Where its documents are; empty when it has none. */
  docs_url?: string;
  /** What the foot of its front page leads to. */
  front_links?: { mn: string; en: string; href: string }[];
  /** What it wears (lib/theme.ts) until a person chooses. */
  look?: string;
  /** Whether the home page shows the sample charts (samples/). */
  samples?: boolean;
};

/** What a platform is for. The assistant is the first page of each; as a place it brings the work page and the dashboard. */
export type Place = 'assistant' | 'apps' | 'developer';
const works: Record<Place, string> = { assistant: '/work', apps: '/apps', developer: '/keys' };

export const useMethods = () => useQuery({ queryKey: ['signin-methods'], queryFn: () => request<Methods>('GET', '/auth/sso/config'), staleTime: 60_000 });

/**
 * usePlatform is what this platform is: many are made from the same code, each
 * with a name and only the places it is for (BRAND_NAME, PLATFORM_PLACES).
 */
export function usePlatform() {
  const { data, isPending } = useMethods();
  const listed = Array.isArray(data?.places) ? data.places.filter((p): p is Place => p in works) : [];
  const places: Place[] = listed.length > 0 ? listed : ['assistant', 'apps'];
  const name = data?.name || 'Nexus';
  useEffect(() => {
    document.title = name;
  }, [name]);
  return {
    name,
    own: name !== 'Nexus',
    isPending,
    docs: data?.docs_url || '',
    links: data?.front_links ?? [],
    look: data?.look,
    samples: data?.samples === true,
    has: (place: Place) => places.includes(place),
    /** The first page is the assistant on every platform; the home of the platform itself is behind the sign beside the logo. */
    home: '/',
    work: works[places[0]!],
  };
}
