-- +goose Up
INSERT INTO asset_type_versions(id,type_id,version,schema)
SELECT '00000000-0000-4002-8000-000000000001',v.type_id,v.version+1,
 jsonb_set(v.schema,'{properties}',(v.schema->'properties') || '{"private_ips": {"type": "array", "title": "内网 IPv4", "maxItems": 100, "items": {"type": "string", "maxLength": 45}}, "public_ips": {"type": "array", "title": "公网 IPv4", "maxItems": 100, "items": {"type": "string", "maxLength": 45}}, "eip_addresses": {"type": "array", "title": "弹性公网 IP（EIP）", "maxItems": 100, "items": {"type": "string", "maxLength": 45}}, "ipv6_addresses": {"type": "array", "title": "IPv6 地址", "maxItems": 100, "items": {"type": "string", "maxLength": 45}}}'::jsonb)
FROM asset_type_versions v
WHERE v.type_id='00000000-0000-4000-8000-000000000001'
AND v.version=(SELECT max(version) FROM asset_type_versions WHERE type_id=v.type_id);
-- +goose Down
DELETE FROM asset_type_versions WHERE id='00000000-0000-4002-8000-000000000001';
