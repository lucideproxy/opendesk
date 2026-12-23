import phoneGlow from "../art/phone.png";
import { Card } from "../components/card.tsx";
import dashboardPhone from "../pictures/dashboard-phone.webp";

export function Phone() {
  return (
    <Card id="phone" title="Works from your phone too" line="Tap, scroll, pinch and type">
      <div className="stage phone-stage">
        <img
          className="stage-glow"
          src={phoneGlow}
          width={720}
          height={390}
          loading="lazy"
          alt=""
        />
        <img
          className="phone"
          src={dashboardPhone}
          width={702}
          height={1260}
          loading="lazy"
          alt="The Dididesk dashboard on a phone"
        />
      </div>
    </Card>
  );
}
