-- +goose Up
CREATE TABLE projects (
 id uuid PRIMARY KEY, code text NOT NULL UNIQUE, name text NOT NULL,
 department_id uuid NOT NULL REFERENCES departments(id), owner_id uuid NOT NULL REFERENCES users(id),
 support_group_id uuid NOT NULL REFERENCES user_groups(id), environment text NOT NULL CHECK(environment IN('development','testing','staging','production')),
 version integer NOT NULL DEFAULT 1, archived boolean NOT NULL DEFAULT false
);
CREATE TABLE asset_types(id uuid PRIMARY KEY,code text NOT NULL UNIQUE,name text NOT NULL,active boolean NOT NULL DEFAULT true);
CREATE TABLE asset_type_versions(
 id uuid PRIMARY KEY,type_id uuid NOT NULL REFERENCES asset_types(id),version integer NOT NULL,
 schema jsonb NOT NULL,created_at timestamptz NOT NULL DEFAULT now(),UNIQUE(type_id,version)
);
CREATE TABLE assets(
 id uuid PRIMARY KEY,code text NOT NULL UNIQUE,name text NOT NULL,type_version_id uuid NOT NULL REFERENCES asset_type_versions(id),
 department_id uuid NOT NULL REFERENCES departments(id),project_id uuid REFERENCES projects(id),
 environment text NOT NULL CHECK(environment IN('development','testing','staging','production')),
 status text NOT NULL CHECK(status IN('planned','registered','in_use','maintenance','pending_retirement','retired')),
 description text NOT NULL DEFAULT '',metadata jsonb NOT NULL DEFAULT '{}',attributes jsonb NOT NULL,
 source text NOT NULL DEFAULT 'manual' CHECK(source IN('manual','import','cloud')),
 version integer NOT NULL DEFAULT 1,deleted_at timestamptz,
 created_at timestamptz NOT NULL DEFAULT now(),updated_at timestamptz NOT NULL DEFAULT now(),updated_by uuid NOT NULL REFERENCES users(id)
);
CREATE INDEX assets_scope_idx ON assets(department_id,deleted_at,created_at,id);
CREATE INDEX assets_attributes_idx ON assets USING gin(attributes);
CREATE TABLE asset_revisions(
 asset_id uuid NOT NULL REFERENCES assets(id),version integer NOT NULL,snapshot jsonb NOT NULL,
 reason text NOT NULL,actor_id uuid NOT NULL REFERENCES users(id),created_at timestamptz NOT NULL DEFAULT now(),PRIMARY KEY(asset_id,version)
);
CREATE TABLE asset_unique_values(
 type_id uuid NOT NULL REFERENCES asset_types(id),field text NOT NULL,value jsonb NOT NULL,asset_id uuid NOT NULL REFERENCES assets(id),
 PRIMARY KEY(type_id,field,value),UNIQUE(asset_id,field)
);
CREATE TABLE asset_groups(id uuid PRIMARY KEY,code text NOT NULL UNIQUE,name text NOT NULL,department_id uuid NOT NULL REFERENCES departments(id),version integer NOT NULL DEFAULT 1);
CREATE TABLE asset_group_members(group_id uuid NOT NULL REFERENCES asset_groups(id),asset_id uuid NOT NULL REFERENCES assets(id),PRIMARY KEY(group_id,asset_id));
CREATE TABLE asset_relation_types(
 id uuid PRIMARY KEY,code text NOT NULL UNIQUE,name text NOT NULL,source_type_id uuid NOT NULL REFERENCES asset_types(id),
 target_type_id uuid NOT NULL REFERENCES asset_types(id),cardinality text NOT NULL CHECK(cardinality IN('one_to_one','one_to_many','many_to_many'))
);
CREATE TABLE asset_relations(
 id uuid PRIMARY KEY,type_id uuid NOT NULL REFERENCES asset_relation_types(id),source_id uuid NOT NULL REFERENCES assets(id),
 target_id uuid NOT NULL REFERENCES assets(id),CHECK(source_id<>target_id),UNIQUE(type_id,source_id,target_id)
);
CREATE TABLE ip_addresses(
 id uuid PRIMARY KEY,network_space text NOT NULL,address inet NOT NULL,department_id uuid NOT NULL REFERENCES departments(id),
 asset_id uuid REFERENCES assets(id),purpose text NOT NULL DEFAULT '',version integer NOT NULL DEFAULT 1,
 CHECK(masklen(address)=CASE family(address) WHEN 4 THEN 32 ELSE 128 END),UNIQUE(network_space,address)
);
INSERT INTO role_permissions(role_id,permission)
SELECT id,permission FROM roles CROSS JOIN unnest(ARRAY[
 'project.read','project.create','project.update','project.delete',
 'cmdb.type.read','cmdb.type.manage','cmdb.asset.read','cmdb.asset.create','cmdb.asset.update','cmdb.asset.delete','cmdb.asset.restore','cmdb.asset.export','cmdb.asset.import',
 'cmdb.group.read','cmdb.group.manage','cmdb.relation.read','cmdb.relation.manage','cmdb.ip.read','cmdb.ip.manage','audit.read'
]) permission WHERE code='platform_admin' ON CONFLICT DO NOTHING;

INSERT INTO asset_types(id,code,name) VALUES('00000000-0000-4000-8000-000000000001','ecs','阿里云 ECS');
INSERT INTO asset_type_versions(id,type_id,version,schema) VALUES('00000000-0000-4001-8000-000000000001','00000000-0000-4000-8000-000000000001',1,'{"type":"object","additionalProperties":false,"properties":{"instance_id":{"type":"string","title":"实例 ID","maxLength":256,"x-unique":false},"cloud_account":{"type":"string","title":"云账号引用","maxLength":256},"region":{"type":"string","title":"地域","maxLength":256},"zone":{"type":"string","title":"可用区","maxLength":256},"instance_type":{"type":"string","title":"实例规格","maxLength":256},"cpu":{"type":"integer","title":"CPU 核数","minimum":0},"memory_mb":{"type":"integer","title":"内存 MB","minimum":0},"gpu":{"type":"integer","title":"GPU 数量","minimum":0},"architecture":{"type":"string","title":"CPU 架构","maxLength":256},"os":{"type":"string","title":"操作系统","maxLength":256},"image_id":{"type":"string","title":"镜像 ID","maxLength":256},"hostname":{"type":"string","title":"主机名","maxLength":256},"runtime_status":{"type":"string","title":"云端运行状态","maxLength":256},"vpc_id":{"type":"string","title":"VPC","maxLength":256},"vswitch_id":{"type":"string","title":"交换机","maxLength":256},"security_groups":{"type":"string","title":"安全组","maxLength":256},"system_disk_gb":{"type":"integer","title":"系统盘 GB","minimum":0},"data_disks":{"type":"string","title":"数据盘说明","maxLength":2000},"bandwidth_mbps":{"type":"integer","title":"带宽 Mbps","minimum":0},"billing_mode":{"type":"string","title":"付费方式","maxLength":256},"renewal_mode":{"type":"string","title":"续费方式","maxLength":256},"created_time":{"type":"string","title":"云端创建时间","maxLength":256},"expiry_time":{"type":"string","title":"云端到期时间","maxLength":256}},"required":["instance_id"]}');
INSERT INTO asset_types(id,code,name) VALUES('00000000-0000-4000-8000-000000000002','rds','阿里云 RDS');
INSERT INTO asset_type_versions(id,type_id,version,schema) VALUES('00000000-0000-4001-8000-000000000002','00000000-0000-4000-8000-000000000002',1,'{"type":"object","additionalProperties":false,"properties":{"instance_id":{"type":"string","title":"实例 ID","maxLength":256,"x-unique":false},"cloud_account":{"type":"string","title":"云账号引用","maxLength":256},"region":{"type":"string","title":"地域","maxLength":256},"zone":{"type":"string","title":"可用区","maxLength":256},"engine":{"type":"string","title":"数据库引擎","maxLength":256},"engine_version":{"type":"string","title":"引擎版本","maxLength":256},"instance_class":{"type":"string","title":"实例规格","maxLength":256},"cpu":{"type":"integer","title":"CPU 核数","minimum":0},"memory_mb":{"type":"integer","title":"内存 MB","minimum":0},"storage_gb":{"type":"integer","title":"容量 GB","minimum":0},"storage_type":{"type":"string","title":"存储类型","maxLength":256},"iops":{"type":"integer","title":"IOPS","minimum":0},"ha_mode":{"type":"string","title":"高可用架构","maxLength":256},"endpoint":{"type":"string","title":"连接域名","maxLength":256},"port":{"type":"integer","title":"端口","minimum":1,"maximum":65535},"vpc_id":{"type":"string","title":"VPC","maxLength":256},"whitelist":{"type":"string","title":"白名单","maxLength":2000},"backup_retention_days":{"type":"integer","title":"备份保留天数","minimum":0},"maintenance_window":{"type":"string","title":"维护窗口","maxLength":256},"encrypted":{"type":"boolean","title":"存储加密"},"billing_mode":{"type":"string","title":"付费方式","maxLength":256},"expiry_time":{"type":"string","title":"到期时间","maxLength":256}},"required":["instance_id"]}');
INSERT INTO asset_types(id,code,name) VALUES('00000000-0000-4000-8000-000000000003','server','物理或虚拟服务器');
INSERT INTO asset_type_versions(id,type_id,version,schema) VALUES('00000000-0000-4001-8000-000000000003','00000000-0000-4000-8000-000000000003',1,'{"type":"object","additionalProperties":false,"properties":{"serial_number":{"type":"string","title":"序列号","maxLength":256,"x-unique":true},"vendor":{"type":"string","title":"厂商","maxLength":256},"model":{"type":"string","title":"型号","maxLength":256},"cpu_model":{"type":"string","title":"CPU 型号","maxLength":256},"cpu_sockets":{"type":"integer","title":"CPU 插槽","minimum":0},"cpu_cores":{"type":"integer","title":"CPU 核数","minimum":0},"memory_mb":{"type":"integer","title":"内存 MB","minimum":0},"disks":{"type":"string","title":"磁盘与 RAID","maxLength":2000},"mac_addresses":{"type":"string","title":"网卡 MAC","maxLength":256},"os":{"type":"string","title":"操作系统","maxLength":256},"kernel":{"type":"string","title":"内核版本","maxLength":256},"datacenter":{"type":"string","title":"机房","maxLength":256},"rack":{"type":"string","title":"机柜","maxLength":256},"rack_unit":{"type":"string","title":"U 位","maxLength":256},"management_endpoint":{"type":"string","title":"管理口地址引用","maxLength":256},"virtualization":{"type":"string","title":"虚拟化平台","maxLength":256},"warranty_expiry":{"type":"string","title":"保修到期时间","maxLength":256}},"required":[]}');
INSERT INTO asset_types(id,code,name) VALUES('00000000-0000-4000-8000-000000000004','database','通用数据库');
INSERT INTO asset_type_versions(id,type_id,version,schema) VALUES('00000000-0000-4001-8000-000000000004','00000000-0000-4000-8000-000000000004',1,'{"type":"object","additionalProperties":false,"properties":{"engine":{"type":"string","title":"数据库引擎","maxLength":256},"engine_version":{"type":"string","title":"引擎版本","maxLength":256},"deployment_mode":{"type":"string","title":"部署模式","maxLength":256},"endpoint":{"type":"string","title":"连接域名","maxLength":256},"port":{"type":"integer","title":"端口","minimum":1,"maximum":65535},"purpose":{"type":"string","title":"用途","maxLength":2000},"backup_policy":{"type":"string","title":"备份策略引用","maxLength":256},"rpo":{"type":"string","title":"RPO","maxLength":256},"rto":{"type":"string","title":"RTO","maxLength":256}},"required":[]}');

-- +goose Down
DROP TABLE ip_addresses,asset_relations,asset_relation_types,asset_group_members,asset_groups,asset_unique_values,asset_revisions,assets,asset_type_versions,asset_types,projects;
