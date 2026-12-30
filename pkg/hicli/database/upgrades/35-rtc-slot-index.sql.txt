-- v35 (compatible with v10+): Add index for m.rtc.slot state events
CREATE INDEX current_state_rtc_slot_idx ON current_state (room_id) WHERE event_type='m.rtc.slot';
