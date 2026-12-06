-- rpicx-open initial schema
-- Generated from the open-source feature set only. Fresh installs use this file; no upgrade path.
--
-- PostgreSQL database dump
--


-- Dumped from database version 18.6 (Ubuntu 18.6-0ubuntu0.26.04.1)
-- Dumped by pg_dump version 18.6 (Ubuntu 18.6-0ubuntu0.26.04.1)

SET statement_timeout = 0;
SET lock_timeout = 0;
SET idle_in_transaction_session_timeout = 0;
SET client_encoding = 'UTF8';
SET standard_conforming_strings = on;
SET check_function_bodies = false;
SET xmloption = content;
SET client_min_messages = warning;
SET row_security = off;

--
-- Name: pgcrypto; Type: EXTENSION; Schema: -; Owner: -
--

CREATE EXTENSION IF NOT EXISTS pgcrypto WITH SCHEMA public;


SET default_tablespace = '';

SET default_table_access_method = heap;

--
-- Name: admin_access_logs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.admin_access_logs (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    admin_id uuid NOT NULL,
    action character varying(100) NOT NULL,
    target_type character varying(50) DEFAULT ''::character varying NOT NULL,
    target_id uuid,
    ip_address inet,
    detail jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: album_assets; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.album_assets (
    album_id uuid NOT NULL,
    asset_id uuid NOT NULL,
    sort_order integer DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: album_collaborators; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.album_collaborators (
    album_id uuid NOT NULL,
    user_id uuid NOT NULL,
    role character varying(20) DEFAULT 'viewer'::character varying NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT album_collaborators_role_check CHECK (((role)::text = ANY ((ARRAY['viewer'::character varying, 'editor'::character varying])::text[])))
);


--
-- Name: albums; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.albums (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    name character varying(200) NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    cover_asset uuid,
    is_public boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone
);


--
-- Name: api_access_logs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.api_access_logs (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    api_key_id uuid,
    user_id uuid,
    endpoint character varying(255) DEFAULT ''::character varying NOT NULL,
    method character varying(10) DEFAULT ''::character varying NOT NULL,
    status_code integer DEFAULT 0 NOT NULL,
    latency_ms integer DEFAULT 0 NOT NULL,
    ip_address inet,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    project_id uuid,
    user_agent character varying(512) DEFAULT ''::character varying NOT NULL,
    referer character varying(1024) DEFAULT ''::character varying NOT NULL,
    query_string text DEFAULT ''::text NOT NULL
);


--
-- Name: api_tokens; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.api_tokens (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    name character varying(100) NOT NULL,
    token_hash character(64) NOT NULL,
    scopes jsonb DEFAULT '[]'::jsonb NOT NULL,
    expires_at timestamp with time zone,
    last_used_at timestamp with time zone,
    revoked_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone
);


--
-- Name: assets; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.assets (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    storage_config_id uuid NOT NULL,
    object_key text NOT NULL,
    original_name text NOT NULL,
    media_type character varying(20) NOT NULL,
    mime_type character varying(255) NOT NULL,
    size_bytes bigint NOT NULL,
    md5 character(32) NOT NULL,
    sha256 character(64) NOT NULL,
    status character varying(20) DEFAULT 'pending'::character varying NOT NULL,
    shot_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    client_batch_id character varying(100),
    content_identifier character varying(255),
    moderation_status character varying(20) DEFAULT 'pending-review'::character varying NOT NULL,
    CONSTRAINT assets_media_type_check CHECK (((media_type)::text = ANY ((ARRAY['image'::character varying, 'video'::character varying, 'live_photo'::character varying])::text[]))),
    CONSTRAINT assets_moderation_status_check CHECK (((moderation_status)::text = ANY ((ARRAY['approved'::character varying, 'pending-review'::character varying, 'blocked'::character varying])::text[]))),
    CONSTRAINT assets_size_bytes_check CHECK ((size_bytes >= 0)),
    CONSTRAINT assets_status_check CHECK (((status)::text = ANY ((ARRAY['pending'::character varying, 'active'::character varying, 'blocked'::character varying])::text[])))
);


--
-- Name: audit_logs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.audit_logs (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    actor_id uuid,
    action character varying(100) NOT NULL,
    resource character varying(100) DEFAULT ''::character varying NOT NULL,
    resource_id uuid,
    ip_address inet DEFAULT '0.0.0.0'::inet NOT NULL,
    user_agent text DEFAULT ''::text NOT NULL,
    before jsonb DEFAULT '{}'::jsonb NOT NULL,
    after jsonb DEFAULT '{}'::jsonb NOT NULL,
    metadata jsonb DEFAULT '{}'::jsonb NOT NULL,
    actor_role character varying(50) DEFAULT ''::character varying NOT NULL,
    request_id character varying(64) DEFAULT ''::character varying NOT NULL,
    result character varying(20) DEFAULT ''::character varying NOT NULL,
    status_code integer DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: captcha_configs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.captcha_configs (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    provider character varying(30) NOT NULL,
    site_key text DEFAULT ''::text NOT NULL,
    credentials jsonb DEFAULT '{}'::jsonb NOT NULL,
    enabled boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: contact_channels; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.contact_channels (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    platform character varying(32) NOT NULL,
    value character varying(512) DEFAULT ''::character varying NOT NULL,
    canonical_url text DEFAULT ''::text NOT NULL,
    qr_file_id uuid,
    enabled boolean DEFAULT true NOT NULL,
    sort_order integer DEFAULT 0 NOT NULL,
    show_on jsonb DEFAULT '["contact_page"]'::jsonb NOT NULL,
    locales jsonb DEFAULT '[]'::jsonb NOT NULL,
    title_i18n jsonb DEFAULT '{}'::jsonb NOT NULL,
    description_i18n jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_by uuid,
    updated_by uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: external_identities; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.external_identities (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    provider character varying(30) NOT NULL,
    provider_id character varying(255) NOT NULL,
    email character varying(320) DEFAULT ''::character varying NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone
);


--
-- Name: feature_configs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.feature_configs (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    feature_key character varying(64) NOT NULL,
    enabled boolean DEFAULT false NOT NULL,
    config jsonb DEFAULT '{}'::jsonb NOT NULL,
    encrypted_secrets bytea,
    updated_by uuid,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: live_photo_parts; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.live_photo_parts (
    live_asset_id uuid NOT NULL,
    asset_id uuid NOT NULL,
    role character varying(10) NOT NULL,
    CONSTRAINT live_photo_parts_role_check CHECK (((role)::text = ANY ((ARRAY['photo'::character varying, 'motion'::character varying])::text[])))
);


--
-- Name: log_archive_jobs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.log_archive_jobs (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    log_table character varying(50) NOT NULL,
    period_start timestamp with time zone NOT NULL,
    period_end timestamp with time zone NOT NULL,
    row_count bigint DEFAULT 0 NOT NULL,
    object_key character varying(512) DEFAULT ''::character varying NOT NULL,
    storage_config_id uuid,
    size_bytes bigint DEFAULT 0 NOT NULL,
    sha256 character(64) DEFAULT ''::bpchar NOT NULL,
    status character varying(20) DEFAULT 'pending'::character varying NOT NULL,
    error text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT log_archive_jobs_status_check CHECK (((status)::text = ANY ((ARRAY['pending'::character varying, 'uploaded'::character varying, 'verified'::character varying, 'purged'::character varying, 'pruned'::character varying, 'failed'::character varying])::text[])))
);


--
-- Name: log_export_tasks; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.log_export_tasks (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    actor_id uuid NOT NULL,
    log_table character varying(50) NOT NULL,
    filters jsonb DEFAULT '{}'::jsonb NOT NULL,
    format character varying(10) DEFAULT 'txt'::character varying NOT NULL,
    status character varying(20) DEFAULT 'pending'::character varying NOT NULL,
    plain boolean DEFAULT false NOT NULL,
    row_count bigint DEFAULT 0 NOT NULL,
    file_path character varying(512) DEFAULT ''::character varying NOT NULL,
    file_name character varying(255) DEFAULT ''::character varying NOT NULL,
    error text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    finished_at timestamp with time zone,
    CONSTRAINT log_export_tasks_format_check CHECK (((format)::text = ANY ((ARRAY['txt'::character varying, 'xlsx'::character varying])::text[]))),
    CONSTRAINT log_export_tasks_status_check CHECK (((status)::text = ANY ((ARRAY['pending'::character varying, 'running'::character varying, 'done'::character varying, 'failed'::character varying, 'expired'::character varying])::text[])))
);


--
-- Name: log_retention_policies; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.log_retention_policies (
    log_table character varying(50) NOT NULL,
    online_days integer NOT NULL,
    backup_days integer NOT NULL,
    archive_enabled boolean DEFAULT true NOT NULL,
    note character varying(255) DEFAULT ''::character varying NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT log_retention_policies_backup_days_check CHECK ((backup_days >= 180)),
    CONSTRAINT log_retention_policies_online_days_check CHECK ((online_days >= 180))
);


--
-- Name: mail_configs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.mail_configs (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    provider character varying(30) NOT NULL,
    host character varying(255) NOT NULL,
    port integer DEFAULT 587 NOT NULL,
    username text DEFAULT ''::text NOT NULL,
    from_address character varying(320) NOT NULL,
    from_name character varying(100) DEFAULT ''::character varying NOT NULL,
    use_tls boolean DEFAULT true NOT NULL,
    credentials jsonb DEFAULT '{}'::jsonb NOT NULL,
    enabled boolean DEFAULT true NOT NULL,
    is_default boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: media_metadata; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.media_metadata (
    asset_id uuid NOT NULL,
    exif jsonb DEFAULT '{}'::jsonb NOT NULL,
    width integer DEFAULT 0 NOT NULL,
    height integer DEFAULT 0 NOT NULL,
    duration_ms bigint DEFAULT 0 NOT NULL,
    frame_rate character varying(32) DEFAULT ''::character varying NOT NULL,
    codec character varying(100) DEFAULT ''::character varying NOT NULL,
    latitude double precision,
    longitude double precision,
    camera_make character varying(100) DEFAULT ''::character varying NOT NULL,
    camera_model character varying(100) DEFAULT ''::character varying NOT NULL,
    iso integer DEFAULT 0 NOT NULL,
    focal_length character varying(32) DEFAULT ''::character varying NOT NULL,
    shutter_speed character varying(32) DEFAULT ''::character varying NOT NULL,
    blurhash character varying(255) DEFAULT ''::character varying NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT media_metadata_duration_ms_check CHECK ((duration_ms >= 0)),
    CONSTRAINT media_metadata_height_check CHECK ((height >= 0)),
    CONSTRAINT media_metadata_iso_check CHECK ((iso >= 0)),
    CONSTRAINT media_metadata_latitude_check CHECK (((latitude IS NULL) OR ((latitude >= ('-90'::integer)::double precision) AND (latitude <= (90)::double precision)))),
    CONSTRAINT media_metadata_longitude_check CHECK (((longitude IS NULL) OR ((longitude >= ('-180'::integer)::double precision) AND (longitude <= (180)::double precision)))),
    CONSTRAINT media_metadata_width_check CHECK ((width >= 0))
);


--
-- Name: mfa_factors; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.mfa_factors (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    totp_secret text NOT NULL,
    recovery_hashes jsonb DEFAULT '[]'::jsonb NOT NULL,
    enabled boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone
);


--
-- Name: moderation_audits; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.moderation_audits (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    asset_id uuid NOT NULL,
    from_status character varying(20) NOT NULL,
    to_status character varying(20) NOT NULL,
    provider character varying(50) DEFAULT ''::character varying NOT NULL,
    reason text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: moderation_configs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.moderation_configs (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    provider character varying(30) NOT NULL,
    endpoint text DEFAULT ''::text NOT NULL,
    credentials jsonb DEFAULT '{}'::jsonb NOT NULL,
    review_image boolean DEFAULT true NOT NULL,
    review_video boolean DEFAULT true NOT NULL,
    enabled boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    region character varying(50) DEFAULT ''::character varying NOT NULL,
    endpoint_type character varying(10) DEFAULT 'external'::character varying NOT NULL,
    image_service character varying(50) DEFAULT 'baselineCheck'::character varying NOT NULL,
    video_service character varying(50) DEFAULT 'videoDetection'::character varying NOT NULL,
    max_frames integer DEFAULT 10 NOT NULL,
    frame_interval integer DEFAULT 1 NOT NULL,
    offline_mode boolean DEFAULT false NOT NULL,
    poll_interval integer DEFAULT 30 NOT NULL,
    poll_timeout integer DEFAULT 600 NOT NULL,
    callback_url text DEFAULT ''::text NOT NULL,
    seed character varying(64) DEFAULT ''::character varying NOT NULL,
    aliyun_uid character varying(64) DEFAULT ''::character varying NOT NULL
);


--
-- Name: notification_sent; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.notification_sent (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    type character varying(50) NOT NULL,
    reference_id character varying(100) NOT NULL,
    recipient_email character varying(320) NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: oauth_configs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.oauth_configs (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    provider character varying(30) NOT NULL,
    client_id text NOT NULL,
    redirect_url text NOT NULL,
    credentials jsonb DEFAULT '{}'::jsonb NOT NULL,
    enabled boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: permissions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.permissions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    resource character varying(100) NOT NULL,
    action character varying(50) NOT NULL,
    description text DEFAULT ''::text NOT NULL
);


--
-- Name: phash_blacklist; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.phash_blacklist (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    hash character(16) NOT NULL,
    distance integer DEFAULT 8 NOT NULL,
    reason text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT phash_blacklist_distance_check CHECK (((distance >= 0) AND (distance <= 64)))
);


--
-- Name: project_api_keys; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.project_api_keys (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    user_id uuid NOT NULL,
    name character varying(100) NOT NULL,
    key_hash character(64) NOT NULL,
    key_prefix character varying(16) NOT NULL,
    scopes jsonb DEFAULT '[]'::jsonb NOT NULL,
    last_used_at timestamp with time zone,
    revoked_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    expires_at timestamp with time zone
);


--
-- Name: project_logs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.project_logs (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    user_id uuid,
    action character varying(100) NOT NULL,
    resource character varying(100) DEFAULT ''::character varying NOT NULL,
    resource_id uuid,
    ip_address inet DEFAULT '0.0.0.0'::inet NOT NULL,
    user_agent text DEFAULT ''::text NOT NULL,
    result character varying(20) DEFAULT 'success'::character varying NOT NULL,
    error text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: project_members; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.project_members (
    project_id uuid NOT NULL,
    user_id uuid NOT NULL,
    role character varying(20) DEFAULT 'viewer'::character varying NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: projects; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.projects (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    name character varying(100) NOT NULL,
    slug character varying(100) NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    created_by uuid NOT NULL,
    status character varying(20) DEFAULT 'active'::character varying NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: refresh_tokens; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.refresh_tokens (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    token_hash character(64) NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    revoked_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    session_id uuid,
    family_id uuid,
    last_used_at timestamp with time zone,
    grace_until timestamp with time zone,
    rotated_to character(64),
    kind character varying(20) DEFAULT 'session'::character varying NOT NULL
);


--
-- Name: role_permissions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.role_permissions (
    role_id uuid NOT NULL,
    permission_id uuid NOT NULL
);


--
-- Name: roles; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.roles (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    name character varying(50) NOT NULL,
    description text DEFAULT ''::text NOT NULL
);


--
-- Name: sessions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.sessions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    refresh_token character(64) NOT NULL,
    device_name character varying(255) DEFAULT ''::character varying NOT NULL,
    user_agent text DEFAULT ''::text NOT NULL,
    ip_address inet DEFAULT '0.0.0.0'::inet NOT NULL,
    last_seen_at timestamp with time zone DEFAULT now() NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    revoked_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    current_token_hash character(64)
);


--
-- Name: share_items; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.share_items (
    share_id uuid NOT NULL,
    asset_id uuid NOT NULL,
    sort_order integer DEFAULT 0 NOT NULL
);


--
-- Name: shares; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.shares (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    asset_id uuid,
    token character varying(64) NOT NULL,
    password_hash character varying(255) DEFAULT ''::character varying NOT NULL,
    expires_at timestamp with time zone,
    created_by uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    album_id uuid
);


--
-- Name: site_files; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.site_files (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    kind character varying(24) NOT NULL,
    status character varying(16) DEFAULT 'ready'::character varying NOT NULL,
    object_key text DEFAULT ''::text NOT NULL,
    content_type character varying(64) DEFAULT ''::character varying NOT NULL,
    width integer DEFAULT 0 NOT NULL,
    height integer DEFAULT 0 NOT NULL,
    size_bytes bigint DEFAULT 0 NOT NULL,
    source character varying(16) DEFAULT 'upload'::character varying NOT NULL,
    created_by uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT site_files_kind_check CHECK (((kind)::text = ANY ((ARRAY['qr'::character varying, 'qualification'::character varying])::text[]))),
    CONSTRAINT site_files_status_check CHECK (((status)::text = ANY ((ARRAY['ready'::character varying, 'pending'::character varying])::text[])))
);


--
-- Name: site_profile; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.site_profile (
    id integer DEFAULT 1 NOT NULL,
    icp_enabled boolean DEFAULT false NOT NULL,
    icp_number text DEFAULT ''::text NOT NULL,
    police_enabled boolean DEFAULT false NOT NULL,
    police_number text DEFAULT ''::text NOT NULL,
    police_code text DEFAULT ''::text NOT NULL,
    police_link_template text DEFAULT 'https://beian.mps.gov.cn/#/query/webSearch?code={code}'::text NOT NULL,
    hosts jsonb DEFAULT '[]'::jsonb NOT NULL,
    company_name text DEFAULT ''::text NOT NULL,
    start_year integer,
    copyright_i18n jsonb DEFAULT '{}'::jsonb NOT NULL,
    updated_by uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT site_profile_singleton CHECK ((id = 1))
);


--
-- Name: storage_configs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.storage_configs (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    name character varying(100) NOT NULL,
    driver character varying(20) NOT NULL,
    endpoint text NOT NULL,
    bucket character varying(255) NOT NULL,
    region character varying(100) DEFAULT ''::character varying NOT NULL,
    base_path text DEFAULT ''::text NOT NULL,
    credentials jsonb DEFAULT '{}'::jsonb NOT NULL,
    is_default boolean DEFAULT false NOT NULL,
    enabled boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    cdn_domain text DEFAULT ''::text NOT NULL,
    CONSTRAINT storage_configs_driver_check CHECK (((driver)::text = ANY ((ARRAY['local'::character varying, 's3'::character varying, 'oss'::character varying])::text[])))
);


--
-- Name: system_configs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.system_configs (
    key character varying(100) NOT NULL,
    value text NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: upload_sessions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.upload_sessions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    project_id uuid NOT NULL,
    storage_config_id uuid CONSTRAINT upload_sessions_storage_id_not_null NOT NULL,
    user_id uuid NOT NULL,
    object_key text NOT NULL,
    filename text DEFAULT ''::text NOT NULL,
    content_type character varying(255) DEFAULT ''::character varying NOT NULL,
    size_bytes bigint DEFAULT 0 NOT NULL,
    status character varying(20) DEFAULT 'pending'::character varying NOT NULL,
    uploaded_at timestamp with time zone,
    expires_at timestamp with time zone NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    moderation_status character varying(20) DEFAULT 'pending-review'::character varying NOT NULL,
    moderation_reason text DEFAULT ''::text NOT NULL
);


--
-- Name: url_bans; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.url_bans (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    pattern_type character varying(20) NOT NULL,
    pattern character varying(512) NOT NULL,
    reason character varying(255) DEFAULT ''::character varying NOT NULL,
    banned_by character varying(64) DEFAULT ''::character varying NOT NULL,
    banned_at timestamp with time zone DEFAULT now() NOT NULL,
    expires_at timestamp with time zone,
    lifted_at timestamp with time zone,
    lifted_by character varying(64) DEFAULT ''::character varying NOT NULL,
    source character varying(32) DEFAULT 'manual_url'::character varying NOT NULL,
    asset_id uuid,
    moderation_info text DEFAULT ''::text NOT NULL
);


--
-- Name: user_action_logs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.user_action_logs (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    action character varying(50) NOT NULL,
    ip_address inet,
    user_agent character varying(255) DEFAULT ''::character varying NOT NULL,
    detail jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: user_roles; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.user_roles (
    user_id uuid NOT NULL,
    role_id uuid NOT NULL
);


--
-- Name: users; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.users (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    email character varying(320),
    password_hash character varying(255) NOT NULL,
    nickname character varying(100) DEFAULT ''::character varying NOT NULL,
    avatar_url text DEFAULT ''::text NOT NULL,
    role character varying(20) DEFAULT 'user'::character varying NOT NULL,
    storage_quota_bytes bigint DEFAULT 0 NOT NULL,
    storage_used_bytes bigint DEFAULT 0 NOT NULL,
    daily_upload_count bigint DEFAULT 0 NOT NULL,
    monthly_traffic_bytes bigint DEFAULT 0 NOT NULL,
    referer_policy jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    deleted_at timestamp with time zone,
    banned_at timestamp with time zone,
    ban_reason text DEFAULT ''::text NOT NULL,
    register_ip inet,
    last_login_ip inet,
    deactivate_status character varying(20) DEFAULT 'none'::character varying NOT NULL,
    deactivate_requested_at timestamp with time zone,
    token_version integer DEFAULT 0 NOT NULL,
    phone character varying(32),
    phone_verified boolean DEFAULT false NOT NULL,
    preferred_language character varying(16) DEFAULT ''::character varying NOT NULL,
    CONSTRAINT users_daily_upload_count_check CHECK ((daily_upload_count >= 0)),
    CONSTRAINT users_monthly_traffic_bytes_check CHECK ((monthly_traffic_bytes >= 0)),
    CONSTRAINT users_preferred_language_check CHECK (((preferred_language)::text = ANY ((ARRAY[''::character varying, 'zh-CN'::character varying, 'zh-TW'::character varying, 'en'::character varying, 'fr'::character varying])::text[]))),
    CONSTRAINT users_role_check CHECK (((role)::text = ANY ((ARRAY['user'::character varying, 'admin'::character varying])::text[]))),
    CONSTRAINT users_storage_quota_bytes_check CHECK ((storage_quota_bytes >= 0)),
    CONSTRAINT users_storage_used_bytes_check CHECK ((storage_used_bytes >= 0))
);


--
-- Name: violation_logs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.violation_logs (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    asset_id uuid,
    user_id uuid,
    violation_type character varying(50) NOT NULL,
    detail jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: waf_allowlist; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.waf_allowlist (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    ip_cidr character varying(64) NOT NULL,
    rule_id character varying(40) DEFAULT ''::character varying NOT NULL,
    reason character varying(255) DEFAULT ''::character varying NOT NULL,
    expires_at timestamp with time zone,
    created_by character varying(64) DEFAULT ''::character varying NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: waf_block_logs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.waf_block_logs (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    source_ip inet,
    method character varying(10) DEFAULT ''::character varying NOT NULL,
    path character varying(512) DEFAULT ''::character varying NOT NULL,
    query character varying(1024) DEFAULT ''::character varying NOT NULL,
    host character varying(255) DEFAULT ''::character varying NOT NULL,
    rule_id character varying(40) DEFAULT ''::character varying NOT NULL,
    rule_group character varying(40) DEFAULT ''::character varying NOT NULL,
    message character varying(500) DEFAULT ''::character varying NOT NULL,
    matched_arg character varying(500) DEFAULT ''::character varying NOT NULL,
    action character varying(20) DEFAULT 'block'::character varying NOT NULL,
    status_code integer DEFAULT 403 NOT NULL,
    user_agent character varying(255) DEFAULT ''::character varying NOT NULL,
    node_name character varying(64) DEFAULT ''::character varying NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: webhook_configs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.webhook_configs (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    name character varying(100) NOT NULL,
    url text NOT NULL,
    secret jsonb DEFAULT '{}'::jsonb NOT NULL,
    events jsonb DEFAULT '[]'::jsonb NOT NULL,
    enabled boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Data for Name: admin_access_logs; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: album_assets; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: album_collaborators; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: albums; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: api_access_logs; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: api_tokens; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: assets; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: audit_logs; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: captcha_configs; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: contact_channels; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: external_identities; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: feature_configs; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: live_photo_parts; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: log_archive_jobs; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: log_export_tasks; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: log_retention_policies; Type: TABLE DATA; Schema: public; Owner: -
--

INSERT INTO public.log_retention_policies (log_table, online_days, backup_days, archive_enabled, note, updated_at) VALUES
  ('violation_logs', '365', '1095', 't', '文件违规记录，涉内容安全合规，备份留存 3 年', '2026-11-21 21:42:21.590473+08'),
  ('user_action_logs', '365', '1095', 't', '用户操作/账号安全记录，备份留存 3 年', '2026-11-21 21:42:21.590473+08'),
  ('api_access_logs', '180', '730', 't', 'API 调用量大，在线仅留 180 天（合规下限）', '2026-11-21 21:42:21.590473+08'),
  ('admin_access_logs', '365', '1095', 't', '管理员操作记录，备份留存 3 年', '2026-11-21 21:42:21.590473+08'),
  ('audit_logs', '365', '1095', 't', '既有总审计表，与新分表并行留存', '2026-11-21 21:42:21.590473+08'),
  ('waf_block_logs', '180', '730', 't', 'WAF 拦截记录，量大且属安全事件线索，在线留 180 天（合规下限）', '2026-11-21 21:42:21.648568+08');


--
-- Data for Name: mail_configs; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: media_metadata; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: mfa_factors; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: moderation_audits; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: moderation_configs; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: notification_sent; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: oauth_configs; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: permissions; Type: TABLE DATA; Schema: public; Owner: -
--

INSERT INTO public.permissions (id, resource, action, description) VALUES
  ('1c35003e-f6bb-4dbb-aaca-9bdba929acf2', 'phash_blacklist', 'read', '查看 pHash 黑名单'),
  ('889e2fef-4178-474a-bdf4-03ea481ecdf8', 'phash_blacklist', 'write', '管理 pHash 黑名单'),
  ('ff92096d-57f8-4d8a-a4a6-d483c4ddbb9a', 'user', 'read', '查看用户'),
  ('8b85e96a-43dc-4103-bfc4-776b5ccf3dfe', 'user', 'ban', '封禁/解封用户'),
  ('2d425d92-40bc-49af-8d46-7dde39617574', 'user', 'role', '调整用户角色'),
  ('22b968fa-dd60-4e39-99fe-414e86f3fcae', 'user', 'logout', '强制用户登出'),
  ('4384f97b-07cf-41ba-b178-c9dcf37e4ec4', 'rbac', 'read', '查看角色权限'),
  ('cb69ef5b-036c-4888-9c30-ae683e8427a8', 'rbac', 'write', '修改角色权限'),
  ('cb182f7a-3489-4842-90f1-d179b0d607cb', 'storage_config', 'read', '查看存储配置'),
  ('a5f55e8f-682e-456d-883f-29e7b9aad544', 'storage_config', 'write', '修改存储配置'),
  ('e6fb887a-63a4-412c-8638-35852d1591d2', 'oauth_config', 'read', '查看 OAuth 配置'),
  ('51535c6c-3a8a-421d-abdb-05d304b87eab', 'oauth_config', 'write', '修改 OAuth 配置'),
  ('f92d4581-7265-4c2e-b1b4-875e07ff5c39', 'system_config', 'read', '查看系统配置'),
  ('2d56683a-8d3f-4f35-b71b-78b3a4ecc6ec', 'system_config', 'write', '修改系统配置'),
  ('7e874244-c895-4db8-a94d-a684379f27a3', 'moderation', 'read', '查看审核队列'),
  ('375bf7a0-4643-45ea-a5ef-a4291e86b84c', 'moderation', 'write', '执行审核操作'),
  ('e8c5ce7e-a5e3-4ff7-9ffc-9a8c6ac22eee', 'captcha_config', 'read', '查看验证码配置'),
  ('c6323c7b-ac92-4704-b69b-74751e7bb456', 'captcha_config', 'write', '修改验证码配置'),
  ('901e3ac5-47ba-4f1b-ab48-126272bc054b', 'site_info', 'read', '查看站点公示配置（联系渠道/备案/协议/资质）'),
  ('e5847481-5ce2-4acd-8415-59cb64cad318', 'site_info', 'write', '编辑站点公示配置（联系渠道/备案/协议/资质）');


--
-- Data for Name: phash_blacklist; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: project_api_keys; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: project_logs; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: project_members; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: projects; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: refresh_tokens; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: role_permissions; Type: TABLE DATA; Schema: public; Owner: -
--

INSERT INTO public.role_permissions (role_id, permission_id) VALUES
  ('31116efe-d66e-4316-80c3-44fc9334fbb8', '1c35003e-f6bb-4dbb-aaca-9bdba929acf2'),
  ('31116efe-d66e-4316-80c3-44fc9334fbb8', '889e2fef-4178-474a-bdf4-03ea481ecdf8'),
  ('31116efe-d66e-4316-80c3-44fc9334fbb8', 'ff92096d-57f8-4d8a-a4a6-d483c4ddbb9a'),
  ('31116efe-d66e-4316-80c3-44fc9334fbb8', '8b85e96a-43dc-4103-bfc4-776b5ccf3dfe'),
  ('31116efe-d66e-4316-80c3-44fc9334fbb8', '2d425d92-40bc-49af-8d46-7dde39617574'),
  ('31116efe-d66e-4316-80c3-44fc9334fbb8', '22b968fa-dd60-4e39-99fe-414e86f3fcae'),
  ('31116efe-d66e-4316-80c3-44fc9334fbb8', '4384f97b-07cf-41ba-b178-c9dcf37e4ec4'),
  ('31116efe-d66e-4316-80c3-44fc9334fbb8', 'cb69ef5b-036c-4888-9c30-ae683e8427a8'),
  ('31116efe-d66e-4316-80c3-44fc9334fbb8', 'cb182f7a-3489-4842-90f1-d179b0d607cb'),
  ('31116efe-d66e-4316-80c3-44fc9334fbb8', 'a5f55e8f-682e-456d-883f-29e7b9aad544'),
  ('bf0b5aa8-ff6b-40f6-8eca-151c8050c613', '1c35003e-f6bb-4dbb-aaca-9bdba929acf2'),
  ('bf0b5aa8-ff6b-40f6-8eca-151c8050c613', '889e2fef-4178-474a-bdf4-03ea481ecdf8'),
  ('bf0b5aa8-ff6b-40f6-8eca-151c8050c613', 'ff92096d-57f8-4d8a-a4a6-d483c4ddbb9a'),
  ('bf0b5aa8-ff6b-40f6-8eca-151c8050c613', '8b85e96a-43dc-4103-bfc4-776b5ccf3dfe'),
  ('bf0b5aa8-ff6b-40f6-8eca-151c8050c613', '22b968fa-dd60-4e39-99fe-414e86f3fcae'),
  ('bf0b5aa8-ff6b-40f6-8eca-151c8050c613', 'e6fb887a-63a4-412c-8638-35852d1591d2'),
  ('31116efe-d66e-4316-80c3-44fc9334fbb8', 'e6fb887a-63a4-412c-8638-35852d1591d2'),
  ('bf0b5aa8-ff6b-40f6-8eca-151c8050c613', '51535c6c-3a8a-421d-abdb-05d304b87eab'),
  ('31116efe-d66e-4316-80c3-44fc9334fbb8', '51535c6c-3a8a-421d-abdb-05d304b87eab'),
  ('bf0b5aa8-ff6b-40f6-8eca-151c8050c613', 'f92d4581-7265-4c2e-b1b4-875e07ff5c39'),
  ('31116efe-d66e-4316-80c3-44fc9334fbb8', 'f92d4581-7265-4c2e-b1b4-875e07ff5c39'),
  ('bf0b5aa8-ff6b-40f6-8eca-151c8050c613', '2d56683a-8d3f-4f35-b71b-78b3a4ecc6ec'),
  ('31116efe-d66e-4316-80c3-44fc9334fbb8', '2d56683a-8d3f-4f35-b71b-78b3a4ecc6ec'),
  ('bf0b5aa8-ff6b-40f6-8eca-151c8050c613', '7e874244-c895-4db8-a94d-a684379f27a3'),
  ('31116efe-d66e-4316-80c3-44fc9334fbb8', '7e874244-c895-4db8-a94d-a684379f27a3'),
  ('bf0b5aa8-ff6b-40f6-8eca-151c8050c613', '375bf7a0-4643-45ea-a5ef-a4291e86b84c'),
  ('31116efe-d66e-4316-80c3-44fc9334fbb8', '375bf7a0-4643-45ea-a5ef-a4291e86b84c'),
  ('bf0b5aa8-ff6b-40f6-8eca-151c8050c613', 'e8c5ce7e-a5e3-4ff7-9ffc-9a8c6ac22eee'),
  ('31116efe-d66e-4316-80c3-44fc9334fbb8', 'e8c5ce7e-a5e3-4ff7-9ffc-9a8c6ac22eee'),
  ('bf0b5aa8-ff6b-40f6-8eca-151c8050c613', 'c6323c7b-ac92-4704-b69b-74751e7bb456'),
  ('31116efe-d66e-4316-80c3-44fc9334fbb8', 'c6323c7b-ac92-4704-b69b-74751e7bb456'),
  ('bf0b5aa8-ff6b-40f6-8eca-151c8050c613', '4384f97b-07cf-41ba-b178-c9dcf37e4ec4'),
  ('bf0b5aa8-ff6b-40f6-8eca-151c8050c613', 'cb69ef5b-036c-4888-9c30-ae683e8427a8'),
  ('bf0b5aa8-ff6b-40f6-8eca-151c8050c613', 'cb182f7a-3489-4842-90f1-d179b0d607cb'),
  ('bf0b5aa8-ff6b-40f6-8eca-151c8050c613', 'a5f55e8f-682e-456d-883f-29e7b9aad544'),
  ('bf0b5aa8-ff6b-40f6-8eca-151c8050c613', '2d425d92-40bc-49af-8d46-7dde39617574'),
  ('bf0b5aa8-ff6b-40f6-8eca-151c8050c613', '901e3ac5-47ba-4f1b-ab48-126272bc054b'),
  ('31116efe-d66e-4316-80c3-44fc9334fbb8', '901e3ac5-47ba-4f1b-ab48-126272bc054b'),
  ('bf0b5aa8-ff6b-40f6-8eca-151c8050c613', 'e5847481-5ce2-4acd-8415-59cb64cad318'),
  ('31116efe-d66e-4316-80c3-44fc9334fbb8', 'e5847481-5ce2-4acd-8415-59cb64cad318');


--
-- Data for Name: roles; Type: TABLE DATA; Schema: public; Owner: -
--

INSERT INTO public.roles (id, name, description) VALUES
  ('a28d3d08-73f3-4191-8fe8-85bfc2ead1b9', 'user', '普通用户'),
  ('bf0b5aa8-ff6b-40f6-8eca-151c8050c613', 'admin', '运营管理员'),
  ('31116efe-d66e-4316-80c3-44fc9334fbb8', 'super_admin', '系统管理员');


--
-- Data for Name: sessions; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: share_items; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: shares; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: site_files; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: site_profile; Type: TABLE DATA; Schema: public; Owner: -
--

INSERT INTO public.site_profile (id, icp_enabled, icp_number, police_enabled, police_number, police_code, police_link_template, hosts, company_name, start_year, copyright_i18n, updated_by, created_at, updated_at) VALUES
  ('1', 'f', '', 'f', '', '', 'https://beian.mps.gov.cn/#/query/webSearch?code={code}', '[]', '', NULL, '{}', NULL, '2026-11-21 21:42:21.766483+08', '2026-11-21 21:42:21.766483+08');


--
-- Data for Name: storage_configs; Type: TABLE DATA; Schema: public; Owner: -
--

INSERT INTO public.storage_configs (id, name, driver, endpoint, bucket, region, base_path, credentials, is_default, enabled, created_at, updated_at, cdn_domain) VALUES
  ('e789a581-9782-49bd-a32b-9b1be04c9990', 'local-default', 'local', '', 'local', '', '', '{}', 't', 't', '2026-11-21 21:42:21.240833+08', '2026-11-21 21:42:21.240833+08', '');


--
-- Data for Name: system_configs; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: upload_sessions; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: url_bans; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: user_action_logs; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: user_roles; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: users; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: violation_logs; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: waf_allowlist; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: waf_block_logs; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Data for Name: webhook_configs; Type: TABLE DATA; Schema: public; Owner: -
--



--
-- Name: admin_access_logs admin_access_logs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.admin_access_logs
    ADD CONSTRAINT admin_access_logs_pkey PRIMARY KEY (id);


--
-- Name: album_assets album_assets_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.album_assets
    ADD CONSTRAINT album_assets_pkey PRIMARY KEY (album_id, asset_id);


--
-- Name: album_collaborators album_collaborators_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.album_collaborators
    ADD CONSTRAINT album_collaborators_pkey PRIMARY KEY (album_id, user_id);


--
-- Name: albums albums_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.albums
    ADD CONSTRAINT albums_pkey PRIMARY KEY (id);


--
-- Name: api_access_logs api_access_logs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.api_access_logs
    ADD CONSTRAINT api_access_logs_pkey PRIMARY KEY (id);


--
-- Name: api_tokens api_tokens_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.api_tokens
    ADD CONSTRAINT api_tokens_pkey PRIMARY KEY (id);


--
-- Name: api_tokens api_tokens_token_hash_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.api_tokens
    ADD CONSTRAINT api_tokens_token_hash_key UNIQUE (token_hash);


--
-- Name: assets assets_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.assets
    ADD CONSTRAINT assets_pkey PRIMARY KEY (id);


--
-- Name: audit_logs audit_logs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.audit_logs
    ADD CONSTRAINT audit_logs_pkey PRIMARY KEY (id);


--
-- Name: captcha_configs captcha_configs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.captcha_configs
    ADD CONSTRAINT captcha_configs_pkey PRIMARY KEY (id);


--
-- Name: captcha_configs captcha_configs_provider_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.captcha_configs
    ADD CONSTRAINT captcha_configs_provider_key UNIQUE (provider);


--
-- Name: contact_channels contact_channels_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.contact_channels
    ADD CONSTRAINT contact_channels_pkey PRIMARY KEY (id);


--
-- Name: external_identities external_identities_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.external_identities
    ADD CONSTRAINT external_identities_pkey PRIMARY KEY (id);


--
-- Name: external_identities external_identities_provider_provider_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.external_identities
    ADD CONSTRAINT external_identities_provider_provider_id_key UNIQUE (provider, provider_id);


--
-- Name: feature_configs feature_configs_feature_key_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.feature_configs
    ADD CONSTRAINT feature_configs_feature_key_key UNIQUE (feature_key);


--
-- Name: feature_configs feature_configs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.feature_configs
    ADD CONSTRAINT feature_configs_pkey PRIMARY KEY (id);


--
-- Name: live_photo_parts live_photo_parts_asset_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.live_photo_parts
    ADD CONSTRAINT live_photo_parts_asset_id_key UNIQUE (asset_id);


--
-- Name: live_photo_parts live_photo_parts_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.live_photo_parts
    ADD CONSTRAINT live_photo_parts_pkey PRIMARY KEY (live_asset_id, asset_id);


--
-- Name: log_archive_jobs log_archive_jobs_log_table_period_start_period_end_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.log_archive_jobs
    ADD CONSTRAINT log_archive_jobs_log_table_period_start_period_end_key UNIQUE (log_table, period_start, period_end);


--
-- Name: log_archive_jobs log_archive_jobs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.log_archive_jobs
    ADD CONSTRAINT log_archive_jobs_pkey PRIMARY KEY (id);


--
-- Name: log_export_tasks log_export_tasks_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.log_export_tasks
    ADD CONSTRAINT log_export_tasks_pkey PRIMARY KEY (id);


--
-- Name: log_retention_policies log_retention_policies_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.log_retention_policies
    ADD CONSTRAINT log_retention_policies_pkey PRIMARY KEY (log_table);


--
-- Name: mail_configs mail_configs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mail_configs
    ADD CONSTRAINT mail_configs_pkey PRIMARY KEY (id);


--
-- Name: mail_configs mail_configs_provider_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mail_configs
    ADD CONSTRAINT mail_configs_provider_key UNIQUE (provider);


--
-- Name: media_metadata media_metadata_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.media_metadata
    ADD CONSTRAINT media_metadata_pkey PRIMARY KEY (asset_id);


--
-- Name: mfa_factors mfa_factors_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mfa_factors
    ADD CONSTRAINT mfa_factors_pkey PRIMARY KEY (id);


--
-- Name: mfa_factors mfa_factors_user_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mfa_factors
    ADD CONSTRAINT mfa_factors_user_id_key UNIQUE (user_id);


--
-- Name: moderation_audits moderation_audits_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.moderation_audits
    ADD CONSTRAINT moderation_audits_pkey PRIMARY KEY (id);


--
-- Name: moderation_configs moderation_configs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.moderation_configs
    ADD CONSTRAINT moderation_configs_pkey PRIMARY KEY (id);


--
-- Name: moderation_configs moderation_configs_provider_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.moderation_configs
    ADD CONSTRAINT moderation_configs_provider_key UNIQUE (provider);


--
-- Name: notification_sent notification_sent_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notification_sent
    ADD CONSTRAINT notification_sent_pkey PRIMARY KEY (id);


--
-- Name: notification_sent notification_sent_type_reference_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notification_sent
    ADD CONSTRAINT notification_sent_type_reference_id_key UNIQUE (type, reference_id);


--
-- Name: oauth_configs oauth_configs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.oauth_configs
    ADD CONSTRAINT oauth_configs_pkey PRIMARY KEY (id);


--
-- Name: oauth_configs oauth_configs_provider_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.oauth_configs
    ADD CONSTRAINT oauth_configs_provider_key UNIQUE (provider);


--
-- Name: permissions permissions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.permissions
    ADD CONSTRAINT permissions_pkey PRIMARY KEY (id);


--
-- Name: permissions permissions_resource_action_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.permissions
    ADD CONSTRAINT permissions_resource_action_key UNIQUE (resource, action);


--
-- Name: phash_blacklist phash_blacklist_hash_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.phash_blacklist
    ADD CONSTRAINT phash_blacklist_hash_key UNIQUE (hash);


--
-- Name: phash_blacklist phash_blacklist_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.phash_blacklist
    ADD CONSTRAINT phash_blacklist_pkey PRIMARY KEY (id);


--
-- Name: project_api_keys project_api_keys_key_hash_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.project_api_keys
    ADD CONSTRAINT project_api_keys_key_hash_key UNIQUE (key_hash);


--
-- Name: project_api_keys project_api_keys_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.project_api_keys
    ADD CONSTRAINT project_api_keys_pkey PRIMARY KEY (id);


--
-- Name: project_logs project_logs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.project_logs
    ADD CONSTRAINT project_logs_pkey PRIMARY KEY (id);


--
-- Name: project_members project_members_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.project_members
    ADD CONSTRAINT project_members_pkey PRIMARY KEY (project_id, user_id);


--
-- Name: projects projects_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projects
    ADD CONSTRAINT projects_pkey PRIMARY KEY (id);


--
-- Name: projects projects_slug_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.projects
    ADD CONSTRAINT projects_slug_key UNIQUE (slug);


--
-- Name: refresh_tokens refresh_tokens_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.refresh_tokens
    ADD CONSTRAINT refresh_tokens_pkey PRIMARY KEY (id);


--
-- Name: refresh_tokens refresh_tokens_token_hash_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.refresh_tokens
    ADD CONSTRAINT refresh_tokens_token_hash_key UNIQUE (token_hash);


--
-- Name: role_permissions role_permissions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.role_permissions
    ADD CONSTRAINT role_permissions_pkey PRIMARY KEY (role_id, permission_id);


--
-- Name: roles roles_name_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.roles
    ADD CONSTRAINT roles_name_key UNIQUE (name);


--
-- Name: roles roles_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.roles
    ADD CONSTRAINT roles_pkey PRIMARY KEY (id);


--
-- Name: sessions sessions_current_token_hash_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.sessions
    ADD CONSTRAINT sessions_current_token_hash_key UNIQUE (current_token_hash);


--
-- Name: sessions sessions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.sessions
    ADD CONSTRAINT sessions_pkey PRIMARY KEY (id);


--
-- Name: sessions sessions_refresh_token_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.sessions
    ADD CONSTRAINT sessions_refresh_token_key UNIQUE (refresh_token);


--
-- Name: share_items share_items_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.share_items
    ADD CONSTRAINT share_items_pkey PRIMARY KEY (share_id, asset_id);


--
-- Name: shares shares_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.shares
    ADD CONSTRAINT shares_pkey PRIMARY KEY (id);


--
-- Name: shares shares_token_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.shares
    ADD CONSTRAINT shares_token_key UNIQUE (token);


--
-- Name: site_files site_files_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.site_files
    ADD CONSTRAINT site_files_pkey PRIMARY KEY (id);


--
-- Name: site_profile site_profile_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.site_profile
    ADD CONSTRAINT site_profile_pkey PRIMARY KEY (id);


--
-- Name: storage_configs storage_configs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.storage_configs
    ADD CONSTRAINT storage_configs_pkey PRIMARY KEY (id);


--
-- Name: system_configs system_configs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.system_configs
    ADD CONSTRAINT system_configs_pkey PRIMARY KEY (key);


--
-- Name: upload_sessions upload_sessions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.upload_sessions
    ADD CONSTRAINT upload_sessions_pkey PRIMARY KEY (id);


--
-- Name: url_bans url_bans_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.url_bans
    ADD CONSTRAINT url_bans_pkey PRIMARY KEY (id);


--
-- Name: user_action_logs user_action_logs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.user_action_logs
    ADD CONSTRAINT user_action_logs_pkey PRIMARY KEY (id);


--
-- Name: user_roles user_roles_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.user_roles
    ADD CONSTRAINT user_roles_pkey PRIMARY KEY (user_id, role_id);


--
-- Name: users users_email_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_email_key UNIQUE (email);


--
-- Name: users users_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_pkey PRIMARY KEY (id);


--
-- Name: violation_logs violation_logs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.violation_logs
    ADD CONSTRAINT violation_logs_pkey PRIMARY KEY (id);


--
-- Name: waf_allowlist waf_allowlist_ip_cidr_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.waf_allowlist
    ADD CONSTRAINT waf_allowlist_ip_cidr_key UNIQUE (ip_cidr);


--
-- Name: waf_allowlist waf_allowlist_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.waf_allowlist
    ADD CONSTRAINT waf_allowlist_pkey PRIMARY KEY (id);


--
-- Name: waf_block_logs waf_block_logs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.waf_block_logs
    ADD CONSTRAINT waf_block_logs_pkey PRIMARY KEY (id);


--
-- Name: webhook_configs webhook_configs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.webhook_configs
    ADD CONSTRAINT webhook_configs_pkey PRIMARY KEY (id);


--
-- Name: idx_admin_access_logs_action_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_admin_access_logs_action_created ON public.admin_access_logs USING btree (action, created_at DESC);


--
-- Name: idx_admin_access_logs_admin_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_admin_access_logs_admin_created ON public.admin_access_logs USING btree (admin_id, created_at DESC);


--
-- Name: idx_admin_access_logs_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_admin_access_logs_created ON public.admin_access_logs USING btree (created_at DESC);


--
-- Name: idx_admin_access_logs_ip_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_admin_access_logs_ip_created ON public.admin_access_logs USING btree (ip_address, created_at DESC);


--
-- Name: idx_admin_access_logs_target_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_admin_access_logs_target_created ON public.admin_access_logs USING btree (target_type, target_id, created_at DESC);


--
-- Name: idx_album_assets_album_sort; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_album_assets_album_sort ON public.album_assets USING btree (album_id, sort_order);


--
-- Name: idx_album_collab_user; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_album_collab_user ON public.album_collaborators USING btree (user_id);


--
-- Name: idx_albums_user_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_albums_user_created ON public.albums USING btree (user_id, created_at DESC);


--
-- Name: idx_api_access_logs_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_api_access_logs_created ON public.api_access_logs USING btree (created_at DESC);


--
-- Name: idx_api_access_logs_endpoint_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_api_access_logs_endpoint_created ON public.api_access_logs USING btree (endpoint, created_at DESC);


--
-- Name: idx_api_access_logs_ip_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_api_access_logs_ip_created ON public.api_access_logs USING btree (ip_address, created_at DESC);


--
-- Name: idx_api_access_logs_key_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_api_access_logs_key_created ON public.api_access_logs USING btree (api_key_id, created_at DESC);


--
-- Name: idx_api_access_logs_project_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_api_access_logs_project_created ON public.api_access_logs USING btree (project_id, created_at DESC);


--
-- Name: idx_api_access_logs_user_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_api_access_logs_user_created ON public.api_access_logs USING btree (user_id, created_at DESC);


--
-- Name: idx_api_tokens_revoked_at; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_api_tokens_revoked_at ON public.api_tokens USING btree (revoked_at);


--
-- Name: idx_api_tokens_user_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_api_tokens_user_id ON public.api_tokens USING btree (user_id);


--
-- Name: idx_assets_content_identifier; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_assets_content_identifier ON public.assets USING btree (user_id, content_identifier);


--
-- Name: idx_assets_moderation_status; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_assets_moderation_status ON public.assets USING btree (moderation_status);


--
-- Name: idx_assets_status; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_assets_status ON public.assets USING btree (status);


--
-- Name: idx_assets_user_client_batch; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_assets_user_client_batch ON public.assets USING btree (user_id, client_batch_id);


--
-- Name: idx_assets_user_created_at; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_assets_user_created_at ON public.assets USING btree (user_id, created_at DESC);


--
-- Name: idx_assets_user_shot_at; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_assets_user_shot_at ON public.assets USING btree (user_id, shot_at DESC);


--
-- Name: idx_audit_logs_action_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_audit_logs_action_created ON public.audit_logs USING btree (action, created_at DESC);


--
-- Name: idx_audit_logs_actor_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_audit_logs_actor_created ON public.audit_logs USING btree (actor_id, created_at DESC);

--
-- Name: idx_audit_logs_request; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_audit_logs_request ON public.audit_logs USING btree (request_id);


--
-- Name: idx_audit_logs_resource_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_audit_logs_resource_created ON public.audit_logs USING btree (resource, resource_id, created_at DESC);


--
-- Name: idx_contact_channels_sort; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_contact_channels_sort ON public.contact_channels USING btree (sort_order, created_at);


--
-- Name: idx_external_identities_user_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_external_identities_user_id ON public.external_identities USING btree (user_id);


--
-- Name: idx_log_archive_jobs_table_status; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_log_archive_jobs_table_status ON public.log_archive_jobs USING btree (log_table, status, period_end DESC);


--
-- Name: idx_log_export_tasks_actor_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_log_export_tasks_actor_created ON public.log_export_tasks USING btree (actor_id, created_at DESC);


--
-- Name: idx_log_export_tasks_status_expires; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_log_export_tasks_status_expires ON public.log_export_tasks USING btree (status, expires_at);


--
-- Name: idx_moderation_audits_asset_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_moderation_audits_asset_created ON public.moderation_audits USING btree (asset_id, created_at DESC);


--
-- Name: idx_notification_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_notification_created ON public.notification_sent USING btree (created_at);


--
-- Name: idx_project_api_keys_project; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_project_api_keys_project ON public.project_api_keys USING btree (project_id);


--
-- Name: idx_project_api_keys_project_live; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_project_api_keys_project_live ON public.project_api_keys USING btree (project_id) WHERE (revoked_at IS NULL);


--
-- Name: idx_project_logs_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_project_logs_created ON public.project_logs USING btree (created_at);


--
-- Name: idx_project_logs_project; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_project_logs_project ON public.project_logs USING btree (project_id);


--
-- Name: idx_project_members_user; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_project_members_user ON public.project_members USING btree (user_id);


--
-- Name: idx_projects_created_by; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_projects_created_by ON public.projects USING btree (created_by);


--
-- Name: idx_refresh_tokens_expires_at; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_refresh_tokens_expires_at ON public.refresh_tokens USING btree (expires_at);


--
-- Name: idx_refresh_tokens_family_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_refresh_tokens_family_id ON public.refresh_tokens USING btree (family_id);


--
-- Name: idx_refresh_tokens_session_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_refresh_tokens_session_id ON public.refresh_tokens USING btree (session_id);


--
-- Name: idx_refresh_tokens_user_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_refresh_tokens_user_id ON public.refresh_tokens USING btree (user_id);


--
-- Name: idx_sessions_expires_at; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_sessions_expires_at ON public.sessions USING btree (expires_at);


--
-- Name: idx_sessions_user_id; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_sessions_user_id ON public.sessions USING btree (user_id);


--
-- Name: idx_share_items_share; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_share_items_share ON public.share_items USING btree (share_id, sort_order);


--
-- Name: idx_shares_album; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_shares_album ON public.shares USING btree (album_id);


--
-- Name: idx_shares_asset; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_shares_asset ON public.shares USING btree (asset_id);


--
-- Name: idx_shares_created_by; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_shares_created_by ON public.shares USING btree (created_by);


--
-- Name: idx_shares_expires; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_shares_expires ON public.shares USING btree (expires_at);


--
-- Name: idx_upload_sessions_project; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_upload_sessions_project ON public.upload_sessions USING btree (project_id);


--
-- Name: idx_upload_sessions_user; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_upload_sessions_user ON public.upload_sessions USING btree (user_id);


--
-- Name: idx_url_bans_active; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_url_bans_active ON public.url_bans USING btree (pattern_type) WHERE (lifted_at IS NULL);


--
-- Name: idx_url_bans_asset; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_url_bans_asset ON public.url_bans USING btree (asset_id) WHERE (asset_id IS NOT NULL);


--
-- Name: idx_url_bans_banned_at; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_url_bans_banned_at ON public.url_bans USING btree (banned_at DESC);


--
-- Name: idx_url_bans_source; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_url_bans_source ON public.url_bans USING btree (source, lifted_at);


--
-- Name: idx_url_bans_type; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_url_bans_type ON public.url_bans USING btree (pattern_type);


--
-- Name: idx_user_action_logs_action_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_user_action_logs_action_created ON public.user_action_logs USING btree (action, created_at DESC);


--
-- Name: idx_user_action_logs_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_user_action_logs_created ON public.user_action_logs USING btree (created_at DESC);


--
-- Name: idx_user_action_logs_ip_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_user_action_logs_ip_created ON public.user_action_logs USING btree (ip_address, created_at DESC);


--
-- Name: idx_user_action_logs_user_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_user_action_logs_user_created ON public.user_action_logs USING btree (user_id, created_at DESC);


--
-- Name: idx_users_banned_at; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_users_banned_at ON public.users USING btree (banned_at);


--
-- Name: idx_users_nickname; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_users_nickname ON public.users USING btree (nickname);


--
-- Name: idx_users_phone; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_users_phone ON public.users USING btree (phone) WHERE (phone IS NOT NULL);


--
-- Name: idx_users_phone_unique; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX idx_users_phone_unique ON public.users USING btree (phone) WHERE (phone IS NOT NULL);


--
-- Name: idx_violation_logs_asset_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_violation_logs_asset_created ON public.violation_logs USING btree (asset_id, created_at DESC);


--
-- Name: idx_violation_logs_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_violation_logs_created ON public.violation_logs USING btree (created_at DESC);


--
-- Name: idx_violation_logs_type_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_violation_logs_type_created ON public.violation_logs USING btree (violation_type, created_at DESC);


--
-- Name: idx_violation_logs_user_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_violation_logs_user_created ON public.violation_logs USING btree (user_id, created_at DESC);


--
-- Name: idx_waf_block_logs_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_waf_block_logs_created ON public.waf_block_logs USING btree (created_at DESC);


--
-- Name: idx_waf_block_logs_group_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_waf_block_logs_group_created ON public.waf_block_logs USING btree (rule_group, created_at DESC);


--
-- Name: idx_waf_block_logs_ip_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_waf_block_logs_ip_created ON public.waf_block_logs USING btree (source_ip, created_at DESC);


--
-- Name: idx_waf_block_logs_rule_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_waf_block_logs_rule_created ON public.waf_block_logs USING btree (rule_id, created_at DESC);


--
-- Name: uq_url_bans_active_pattern; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX uq_url_bans_active_pattern ON public.url_bans USING btree (pattern_type, pattern) WHERE (lifted_at IS NULL);


--
-- Name: album_assets album_assets_album_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.album_assets
    ADD CONSTRAINT album_assets_album_id_fkey FOREIGN KEY (album_id) REFERENCES public.albums(id) ON DELETE CASCADE;


--
-- Name: album_assets album_assets_asset_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.album_assets
    ADD CONSTRAINT album_assets_asset_id_fkey FOREIGN KEY (asset_id) REFERENCES public.assets(id) ON DELETE CASCADE;


--
-- Name: album_collaborators album_collaborators_album_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.album_collaborators
    ADD CONSTRAINT album_collaborators_album_id_fkey FOREIGN KEY (album_id) REFERENCES public.albums(id) ON DELETE CASCADE;


--
-- Name: album_collaborators album_collaborators_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.album_collaborators
    ADD CONSTRAINT album_collaborators_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: albums albums_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.albums
    ADD CONSTRAINT albums_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: api_tokens api_tokens_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.api_tokens
    ADD CONSTRAINT api_tokens_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: assets assets_storage_config_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.assets
    ADD CONSTRAINT assets_storage_config_id_fkey FOREIGN KEY (storage_config_id) REFERENCES public.storage_configs(id);


--
-- Name: assets assets_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.assets
    ADD CONSTRAINT assets_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id);


--
-- Name: audit_logs audit_logs_actor_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.audit_logs
    ADD CONSTRAINT audit_logs_actor_id_fkey FOREIGN KEY (actor_id) REFERENCES public.users(id) ON DELETE SET NULL;


--
-- Name: contact_channels contact_channels_created_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.contact_channels
    ADD CONSTRAINT contact_channels_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE SET NULL;


--
-- Name: contact_channels contact_channels_qr_file_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.contact_channels
    ADD CONSTRAINT contact_channels_qr_file_id_fkey FOREIGN KEY (qr_file_id) REFERENCES public.site_files(id) ON DELETE SET NULL;


--
-- Name: contact_channels contact_channels_updated_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.contact_channels
    ADD CONSTRAINT contact_channels_updated_by_fkey FOREIGN KEY (updated_by) REFERENCES public.users(id) ON DELETE SET NULL;


--
-- Name: external_identities external_identities_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.external_identities
    ADD CONSTRAINT external_identities_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: feature_configs feature_configs_updated_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.feature_configs
    ADD CONSTRAINT feature_configs_updated_by_fkey FOREIGN KEY (updated_by) REFERENCES public.users(id) ON DELETE SET NULL;


--
-- Name: live_photo_parts live_photo_parts_asset_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.live_photo_parts
    ADD CONSTRAINT live_photo_parts_asset_id_fkey FOREIGN KEY (asset_id) REFERENCES public.assets(id) ON DELETE CASCADE;


--
-- Name: live_photo_parts live_photo_parts_live_asset_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.live_photo_parts
    ADD CONSTRAINT live_photo_parts_live_asset_id_fkey FOREIGN KEY (live_asset_id) REFERENCES public.assets(id) ON DELETE CASCADE;


--
-- Name: media_metadata media_metadata_asset_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.media_metadata
    ADD CONSTRAINT media_metadata_asset_id_fkey FOREIGN KEY (asset_id) REFERENCES public.assets(id) ON DELETE CASCADE;


--
-- Name: mfa_factors mfa_factors_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.mfa_factors
    ADD CONSTRAINT mfa_factors_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: moderation_audits moderation_audits_asset_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.moderation_audits
    ADD CONSTRAINT moderation_audits_asset_id_fkey FOREIGN KEY (asset_id) REFERENCES public.assets(id) ON DELETE CASCADE;


--
-- Name: project_api_keys project_api_keys_project_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.project_api_keys
    ADD CONSTRAINT project_api_keys_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id) ON DELETE CASCADE;


--
-- Name: project_api_keys project_api_keys_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.project_api_keys
    ADD CONSTRAINT project_api_keys_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: project_logs project_logs_project_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.project_logs
    ADD CONSTRAINT project_logs_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id) ON DELETE CASCADE;


--
-- Name: project_members project_members_project_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.project_members
    ADD CONSTRAINT project_members_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id) ON DELETE CASCADE;


--
-- Name: project_members project_members_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.project_members
    ADD CONSTRAINT project_members_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: refresh_tokens refresh_tokens_session_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.refresh_tokens
    ADD CONSTRAINT refresh_tokens_session_id_fkey FOREIGN KEY (session_id) REFERENCES public.sessions(id) ON DELETE SET NULL;


--
-- Name: refresh_tokens refresh_tokens_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.refresh_tokens
    ADD CONSTRAINT refresh_tokens_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: role_permissions role_permissions_permission_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.role_permissions
    ADD CONSTRAINT role_permissions_permission_id_fkey FOREIGN KEY (permission_id) REFERENCES public.permissions(id) ON DELETE CASCADE;


--
-- Name: role_permissions role_permissions_role_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.role_permissions
    ADD CONSTRAINT role_permissions_role_id_fkey FOREIGN KEY (role_id) REFERENCES public.roles(id) ON DELETE CASCADE;


--
-- Name: sessions sessions_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.sessions
    ADD CONSTRAINT sessions_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: share_items share_items_asset_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.share_items
    ADD CONSTRAINT share_items_asset_id_fkey FOREIGN KEY (asset_id) REFERENCES public.assets(id) ON DELETE CASCADE;


--
-- Name: share_items share_items_share_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.share_items
    ADD CONSTRAINT share_items_share_id_fkey FOREIGN KEY (share_id) REFERENCES public.shares(id) ON DELETE CASCADE;


--
-- Name: shares shares_album_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.shares
    ADD CONSTRAINT shares_album_id_fkey FOREIGN KEY (album_id) REFERENCES public.albums(id) ON DELETE CASCADE;


--
-- Name: shares shares_asset_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.shares
    ADD CONSTRAINT shares_asset_id_fkey FOREIGN KEY (asset_id) REFERENCES public.assets(id) ON DELETE CASCADE;


--
-- Name: shares shares_created_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.shares
    ADD CONSTRAINT shares_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: site_files site_files_created_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.site_files
    ADD CONSTRAINT site_files_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id) ON DELETE SET NULL;


--
-- Name: site_profile site_profile_updated_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.site_profile
    ADD CONSTRAINT site_profile_updated_by_fkey FOREIGN KEY (updated_by) REFERENCES public.users(id) ON DELETE SET NULL;


--
-- Name: upload_sessions upload_sessions_project_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.upload_sessions
    ADD CONSTRAINT upload_sessions_project_id_fkey FOREIGN KEY (project_id) REFERENCES public.projects(id) ON DELETE CASCADE;


--
-- Name: upload_sessions upload_sessions_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.upload_sessions
    ADD CONSTRAINT upload_sessions_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: user_roles user_roles_role_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.user_roles
    ADD CONSTRAINT user_roles_role_id_fkey FOREIGN KEY (role_id) REFERENCES public.roles(id) ON DELETE CASCADE;


--
-- Name: user_roles user_roles_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.user_roles
    ADD CONSTRAINT user_roles_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- PostgreSQL database dump complete
--


