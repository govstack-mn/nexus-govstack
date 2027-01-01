import { useMemo, useState } from 'react';
import type { ReactNode } from 'react';
import { useAtomValue } from 'jotai';
import { langAtom, useT } from '../lib/i18n';
import { AreaLayersTwoTone } from '../parts/area-layers/two-tone';
import { ShareTwoTone } from '../parts/area-share/two-tone';
import { BuildTwoTone } from '../parts/bar-build/two-tone';
import { BarGoalTwoTone } from '../parts/bar-goal/two-tone';
import { BarRankingTwoTone } from '../parts/bar-ranking/two-tone';
import { BarSpreadTwoTone } from '../parts/bar-spread/two-tone';
import { BarUpDownTwoTone } from '../parts/bar-up-down/two-tone';
import { BarVersusTwoTone } from '../parts/bar-versus/two-tone';
import { BusyHoursTwoTone } from '../parts/busy-hours/two-tone';
import { FunnelTwoTone } from '../parts/funnel/two-tone';
import { GaugeTwoTone } from '../parts/gauge/two-tone';
import { LineTwoTone } from '../parts/line-chart/two-tone';
import { LineSeveralTwoTone } from '../parts/line-several/two-tone';
import { LineYearTwoTone } from '../parts/line-year/two-tone';
import { NetworkTwoTone } from '../parts/network/two-tone';
import { PieTwoTone } from '../parts/pie/two-tone';
import { ProgressTwoTone } from '../parts/progress/two-tone';
import { RankRaceTwoTone } from '../parts/rank-race/two-tone';
import { UptimeTwoTone } from '../parts/uptime/two-tone';
import { YearDaysTwoTone } from '../parts/year-days/two-tone';
import { Icon } from '../shell/icons';
import { Switcher } from '../ui';
import { days, hourly, iso, months, servedIn, split } from './data';
import { mn } from './words';
import './samples.css';

const groups = ['time', 'compare', 'parts', 'work'] as const;
type Group = (typeof groups)[number];

/**
 * Samples are all kinds of chart this platform can draw, with made-up figures
 * (data.ts), to see what a page of real ones would be like. The platform shows
 * them only where its setting brand.samples says so, and they say what they are.
 */
export function Samples() {
  const t = useT();
  const [group, setGroup] = useState<Group>('time');
  return (
    <section className="samples" aria-label={t('samples.title')}>
      <header>
        <h2>{t('samples.title')}</h2>
        <b>{t('samples.made')}</b>
        <Switcher label={t('samples.title')} options={groups.map((id) => ({ id, text: t(`samples.${id}`) }))} value={group} onChange={setGroup} />
      </header>
      <div className="samples-charts" key={group}>
        {useCharts(group).map((chart, i) => (
          <div key={i}>{chart}</div>
        ))}
      </div>
    </section>
  );
}

function useCharts(group: Group): ReactNode[] {
  const lang = useAtomValue(langAtom);
  return useMemo(() => {
    const say = (own: string, english: string) => (lang === 'mn' ? own : english);
    const own = <K extends keyof typeof mn>(name: K) => (lang === 'mn' ? mn[name] : undefined);
    const common = { locale: lang === 'mn' ? 'mn' : 'en-GB' };
    const services = say('үйлчилгээ', 'services');
    const channels = [
      { name: say('Вэб', 'Web'), icon: <Icon name="site" /> },
      { name: say('Гар утас', 'Phone app'), icon: <Icon name="chat" /> },
      { name: say('Нэг цэг', 'Service point'), icon: <Icon name="building" /> },
      { name: say('Лавлах утас', 'Call centre'), icon: <Icon name="users" /> },
    ];
    const year = months(12);
    /** The share of a channel moves to the phone through the year. */
    const byMonth = year.map((m, i) => split(servedIn(m), [40 - i * 0.3, 18 + i * 1.3, 30 - i * 0.8, 12 - i * 0.3], m));
    const channelSeries = channels.map((c, k) => ({ ...c, points: year.map((x, i) => ({ x, y: byMonth[i]![k]! })) }));
    const kinds = [
      say('Оршин суугаа хаягийн лавлагаа', 'Proof of address'),
      say('Нийгмийн даатгалын лавлагаа', 'Social insurance record'),
      say('Гадаад паспорт', 'Passport'),
      say('Жолооны үнэмлэх', 'Driving licence'),
      say('Тээврийн хэрэгслийн бүртгэл', 'Vehicle registration'),
      say('Газрын лавлагаа', 'Land record'),
    ];
    const byKind = year.slice(-6).map((m, i) => split(servedIn(m), [30, 24 - i, 11 + i * 2.2, 15, 9 + i * 1.5, 8], `kind/${m}`));
    const yesterday = iso(1);
    const number = (y: number) => Math.round(y);

    switch (group) {
      case 'time':
        return [
          <LineTwoTone
            {...common}
            title={say('Үйлчилгээ, цагаар', 'Services by the hour')}
            labels={own('line')}
            series={{ name: say('Өчигдөр', 'Yesterday'), points: hourly(yesterday) }}
            compareWith={{ name: say('Долоо хоногийн өмнө', 'A week before'), points: hourly(iso(8)) }}
          />,
          <LineYearTwoTone {...common} title={say('Жилийн явц', 'The year')} labels={own('year')} {...wholeYears()} />,
          <AreaLayersTwoTone {...common} title={say('Үйлчилгээ, сувгаар', 'Services by channel')} labels={own('layers')} series={channelSeries} />,
          <LineSeveralTwoTone {...common} title={say('Сувгуудын өсөлт', 'How the channels grow')} labels={own('several')} series={channelSeries} />,
          <YearDaysTwoTone
            {...common}
            title={say('Жилийн өдөр бүр', 'Every day of the year')}
            labels={own('yearDays')}
            weekStart={1}
            now={yesterday}
            series={{ name: services, one: say('үйлчилгээ', 'service'), points: days(365) }}
          />,
        ];
      case 'compare':
        return [
          <BarVersusTwoTone
            {...common}
            title={say('Хоёр долоо хоног', 'Two weeks')}
            labels={own('versus')}
            series={{ name: say('Сүүлийн 7 хоног', 'Last 7 days'), points: days(7) }}
            previous={{ name: say('Өмнөх 7 хоног', 'The 7 before'), points: days(7, 7) }}
          />,
          <BarGoalTwoTone
            {...common}
            title={say('Өдрийн зорилт: 400', 'A day’s goal: 400')}
            labels={own('goal')}
            goal={400}
            series={{ name: services, points: days(7) }}
          />,
          <RankRaceTwoTone
            {...common}
            title={say('Байр хэрхэн солигдсон', 'Who passed whom')}
            labels={own('race')}
            defaultSelected={kinds[2]!}
            series={kinds.map((name, k) => ({ name, points: year.slice(-6).map((x, i) => ({ x, y: byKind[i]![k]! })) }))}
          />,
          <BarRankingTwoTone
            {...common}
            title={say('Эрэлттэй үйлчилгээ', 'Most asked for')}
            labels={own('ranking')}
            series={{ name: services, points: kinds.map((x, i) => ({ x, y: byKind[5]![i]! })) }}
          />,
          <BarUpDownTwoTone
            {...common}
            title={say('Төсвийн хэмнэлт, сая ₮', 'Budget kept, million ₮')}
            labels={own('upDown')}
            series={{ name: say('Хэмнэлт', 'Kept'), points: year.slice(-8).map((x, i) => ({ x, y: number([12, -7, 18, 24, -11, 9, 31, 16][i]!) })) }}
          />,
        ];
      case 'parts':
        return [
          <PieTwoTone
            {...common}
            title={say('Сувгийн хувь', 'Share of the channels')}
            period={say('Өнгөрсөн сар', 'Last month')}
            labels={own('pie')}
            items={channels.map((c, k) => ({ label: c.name, icon: c.icon, value: byMonth[11]![k]! }))}
          />,
          <ShareTwoTone {...common} title={say('Хувь хэрхэн өөрчлөгдсөн', 'How the shares moved')} labels={own('share')} series={channelSeries} />,
          <FunnelTwoTone
            {...common}
            title={say('Хүсэлтийн зам', 'The way of a request')}
            unit={say('хүсэлт', 'requests')}
            labels={own('funnel')}
            items={[
              { label: say('Үйлчилгээг нээсэн', 'Opened the service'), value: 9515 },
              { label: say('Нэвтэрсэн', 'Signed in'), value: 7840 },
              { label: say('Маягт бөглөсөн', 'Filled in the form'), value: 6125 },
              { label: say('Гарын үсэг зурсан', 'Signed'), value: 5630 },
              { label: say('Шийдвэрлэсэн', 'Decided'), value: 5210 },
            ]}
          />,
          <BuildTwoTone
            {...common}
            title={say('Төсвийн зарцуулалт, сая ₮', 'Where the budget went, million ₮')}
            labels={own('build')}
            lines={[
              { label: say('Батлагдсан төсөв', 'Budget'), value: 480, icon: <Icon name="money" /> },
              { label: say('Цалин', 'Salaries'), value: -214, icon: <Icon name="users" /> },
              { label: say('Сервер, сүлжээ', 'Servers and network'), value: -86, icon: <Icon name="plug" /> },
              { label: say('Хөгжүүлэлт', 'Development'), value: -73, icon: <Icon name="code" /> },
              { label: say('Буцаан олголт', 'Paid back'), value: 18, icon: <Icon name="download" /> },
            ]}
          />,
          <BarSpreadTwoTone
            {...common}
            title={say('Хүлээсэн хугацаа', 'How long people waited')}
            labels={own('spread') ?? { upTo: 'Up to {to} min', between: '{from} to {to} min', over: 'More than {from} min' }}
            series={{
              name: say('хүсэлт', 'requests'),
              points: [
                { x: 5, y: 1840 },
                { x: 10, y: 3265 },
                { x: 15, y: 2410 },
                { x: 30, y: 1285 },
                { x: 60, y: 540 },
                { x: null, y: 175 },
              ],
            }}
          />,
        ];
      case 'work':
        return [
          <GaugeTwoTone
            {...common}
            title={say('Шийдвэрлэх дундаж хугацаа', 'Time to decide')}
            labels={own('gauge')}
            value={34}
            usual={42}
            unit={say('мин', 'min')}
            ranges={[
              { label: say('Хурдан', 'Fast'), to: 40, tone: 'good' },
              { label: say('Удаан', 'Slow'), to: 60, tone: 'fair' },
              { label: say('Хэт удаан', 'Too slow'), to: 90, tone: 'bad' },
            ]}
          />,
          <ProgressTwoTone
            {...common}
            title={say('Өнөөдрийн ажил', 'Today’s work')}
            labels={own('progress')}
            items={[
              { label: say('Хүсэлт шийдвэрлэх', 'Requests'), value: 318, total: 412, active: 27 },
              { label: say('Лавлагаа олгох', 'Records given'), value: 186, total: 204, active: 6 },
              { label: say('Гомдолд хариулах', 'Complaints answered'), value: 23, total: 40, active: 5 },
              { label: say('Баримт шалгах', 'Documents checked'), value: 96, total: 96 },
            ]}
          />,
          <NetworkTwoTone
            {...common}
            title={say('Хүсэлт хаагуур явдаг', 'Where requests go')}
            labels={own('network')}
            parts={[
              { id: 'web', label: channels[0]!.name },
              { id: 'phone', label: channels[1]!.name },
              { id: 'point', label: channels[2]!.name },
              { id: 'nexus', label: 'Nexus' },
              { id: 'people', label: say('Иргэний бүртгэл', 'Civil register') },
              { id: 'pay', label: say('Төлбөр', 'Payment') },
              { id: 'notify', label: say('Мэдэгдэл', 'Messages') },
            ]}
            links={[
              { from: 'web', to: 'nexus', value: 186 },
              { from: 'phone', to: 'nexus', value: 148 },
              { from: 'point', to: 'nexus', value: 78 },
              { from: 'nexus', to: 'people', value: 236 },
              { from: 'nexus', to: 'pay', value: 104 },
              { from: 'nexus', to: 'notify', value: 72 },
            ]}
          />,
          <BusyHoursTwoTone
            {...common}
            title={say('Ачаалалтай цаг', 'Busy hours')}
            period={say('сүүлийн 4 долоо хоног', 'last 4 weeks')}
            unit={{ one: say('үйлчилгээ', 'service'), many: services }}
            labels={own('busy')}
            series={{ name: services, points: days(28).flatMap((d) => hourly(d.x)) }}
          />,
          <UptimeTwoTone
            {...common}
            title={say('Саадгүй ажилласан өдөр', 'Days without a fault')}
            labels={own('uptime')}
            now={iso(0)}
            days={60}
            services={[
              { name: say('Нэвтрэлт', 'Sign-in'), faults: [{ start: `${iso(41)}T10:15`, minutes: 12 }] },
              {
                name: say('Төлбөр', 'Payment'),
                faults: [
                  { start: `${iso(52)}T14:05`, minutes: 35 },
                  { start: `${iso(18)}T09:40`, minutes: 21 },
                ],
              },
              { name: say('Мэдээлэл солилцоо', 'Data exchange'), faults: [{ start: `${iso(27)}T22:30`, minutes: 64 }] },
              { name: say('Мэдэгдэл', 'Messages'), faults: [] },
            ]}
          />,
        ];
    }
  }, [group, lang]);
}

/** wholeYears is this year against the last one, or in January, when there is nothing of it yet, the two before. */
function wholeYears() {
  const last = months(1)[0]!;
  const year = Number(last.slice(0, 4));
  const of = (y: number, count: number) => ({
    name: String(y),
    points: Array.from({ length: count }, (_, i) => `${y}-${String(i + 1).padStart(2, '0')}`).map((x) => ({ x, y: servedIn(x) })),
  });
  return { series: of(year, Number(last.slice(5))), compareWith: of(year - 1, 12) };
}
